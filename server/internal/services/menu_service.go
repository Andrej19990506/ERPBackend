package services

import (
	"encoding/json"
	"log"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/utils"
)

const MenuUpdateChannel = "menu:update" // Канал для Pub/Sub обновлений меню

// MenuService управляет загрузкой и кэшированием меню из БД
type MenuService struct {
	db             *gorm.DB
	redisUtil      *utils.RedisClient // Redis для Pub/Sub
	mu             sync.RWMutex
	lastUpdate     time.Time
	updateInterval time.Duration
	stopPubSub     chan struct{} // Канал для остановки Pub/Sub
}

// NewMenuService создает новый сервис меню
func NewMenuService(db *gorm.DB, redisUtil *utils.RedisClient) *MenuService {
	return &MenuService{
		db:             db,
		redisUtil:      redisUtil,
		updateInterval: 5 * time.Minute, // Fallback: обновляем каждые 5 минут
		stopPubSub:     make(chan struct{}),
	}
}

// getIngredientComposition формирует список названий обязательных ингредиентов
func getIngredientComposition(ingredients []models.RecipeIngredient) []string {
	var names []string
	for _, ing := range ingredients {
		if !ing.IsOptional && ing.Nomenclature != nil && ing.Nomenclature.Name != "" {
			names = append(names, ing.Nomenclature.Name)
		}
	}
	return names
}

// getOptionalIngredients формирует список опциональных ингредиентов (можно убрать)
func getOptionalIngredients(ingredients []models.RecipeIngredient) []string {
	var names []string
	for _, ing := range ingredients {
		if ing.IsOptional && ing.Nomenclature != nil && ing.Nomenclature.Name != "" {
			names = append(names, ing.Nomenclature.Name)
		}
	}
	return names
}

// nutritionResult — результат расчёта КБЖУ для блюда
type nutritionResult struct {
	CaloriesTotal   float64
	ProteinTotal    float64
	FatTotal        float64
	CarbsTotal      float64
	CaloriesPer100g float64
	ProteinPer100g  float64
	FatPer100g      float64
	CarbsPer100g    float64
	WeightGrams     float64
}

// calculateNutrition считает КБЖУ блюда по ингредиентам рецепта.
// Логика: для каждого ингредиента берём его нетто-граммаж из рецепта
// и КБЖУ на 100г из номенклатуры. Итоговые значения нормируются на 100г.
func calculateNutrition(ingredients []models.RecipeIngredient) nutritionResult {
	var totalWeight, totalCal, totalProt, totalFat, totalCarb float64

	for _, ing := range ingredients {
		if ing.Nomenclature == nil {
			continue
		}
		// Количество ингредиента в граммах (net после yield correction)
		qtyG := ing.Quantity
		if qtyG <= 0 {
			continue
		}
		nom := ing.Nomenclature
		totalCal += qtyG * nom.CaloriesPer100g / 100
		totalProt += qtyG * nom.ProteinPer100g / 100
		totalFat += qtyG * nom.FatPer100g / 100
		totalCarb += qtyG * nom.CarbsPer100g / 100
		totalWeight += qtyG
	}

	res := nutritionResult{
		CaloriesTotal: round2(totalCal),
		ProteinTotal:  round2(totalProt),
		FatTotal:      round2(totalFat),
		CarbsTotal:    round2(totalCarb),
		WeightGrams:   round2(totalWeight),
	}
	if totalWeight > 0 {
		res.CaloriesPer100g = round2(totalCal / totalWeight * 100)
		res.ProteinPer100g = round2(totalProt / totalWeight * 100)
		res.FatPer100g = round2(totalFat / totalWeight * 100)
		res.CarbsPer100g = round2(totalCarb / totalWeight * 100)
	}
	return res
}

// round2 округляет до 2 знаков после запятой
func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// LoadMenu загружает меню из БД и обновляет in-memory кэш
// Потокобезопасно: сначала создает новые мапы, потом атомарно заменяет
// Оптимизировано: загружает все Recipe с ингредиентами одним запросом (избегает N+1)
func (ms *MenuService) LoadMenu() error {
	// 1. Загружаем все активные Recipe с ингредиентами одним запросом (оптимизация N+1)
	// ВАЖНО: Загружаем только Sales Recipes (IsSemiFinished = false) - готовые товары для продажи
	// Production Recipes (IsSemiFinished = true) - это полуфабрикаты, они не должны быть в меню
	var allRecipes []models.Recipe
	if err := ms.db.Where("is_active = true AND is_semi_finished = false AND deleted_at IS NULL").
		Preload("Ingredients"). // Все ингредиенты (и опциональные тоже — для is_optional)
		Preload("Ingredients.Nomenclature").
		Find(&allRecipes).Error; err != nil {
		log.Printf("⚠️ Ошибка загрузки Recipe: %v", err)
	}

	// Загружаем все варианты одним запросом (оптимизация N+1)
	var allVariants []models.ProductVariant
	if err := ms.db.Where("is_active = true AND deleted_at IS NULL").
		Order("recipe_id, sort_order ASC").
		Find(&allVariants).Error; err != nil {
		log.Printf("⚠️ Ошибка загрузки вариантов: %v", err)
	}
	// Индекс вариантов по recipe_id
	variantsByRecipeID := make(map[string][]models.ProductVariant)
	for _, v := range allVariants {
		variantsByRecipeID[v.RecipeID] = append(variantsByRecipeID[v.RecipeID], v)
	}

	// Фильтруем Recipe: оставляем только те, у которых MenuItemID связан с NomenclatureItem с IsSaleable=true
	// Это гарантирует, что в меню попадают только товары, явно помеченные как "для продажи"
	var saleableRecipes []models.Recipe
	for i := range allRecipes {
		recipe := &allRecipes[i]
		// Если MenuItemID не указан, пропускаем (старая логика по имени все еще работает)
		if recipe.MenuItemID == nil || *recipe.MenuItemID == "" {
			saleableRecipes = append(saleableRecipes, *recipe)
			continue
		}

		// Проверяем, что связанный NomenclatureItem имеет IsSaleable=true И IsReadyForSale=true
		var nomenclature models.NomenclatureItem
		if err := ms.db.Where("id = ? AND is_saleable = true AND is_ready_for_sale = true AND is_active = true AND deleted_at IS NULL", *recipe.MenuItemID).
			First(&nomenclature).Error; err == nil {
			// NomenclatureItem найден, помечен как saleable И готов к продаже - добавляем в список
			saleableRecipes = append(saleableRecipes, *recipe)
		} else {
			// Не основное блюдо — доп/модификатор, крепится к пиццам, не продаётся самостоятельно
		}
	}

	// Используем отфильтрованный список
	allRecipes = saleableRecipes

	// Создаем индекс Recipe по имени для быстрого поиска
	recipeIndexByName := make(map[string]*models.Recipe)
	recipeIndexByMenuItemID := make(map[string]*models.Recipe)
	for i := range allRecipes {
		recipe := &allRecipes[i]
		// Индекс по имени (case-insensitive ключ)
		key := strings.ToLower(recipe.Name)
		if _, exists := recipeIndexByName[key]; !exists {
			recipeIndexByName[key] = recipe
		}
		// Индекс по MenuItemID (если есть)
		if recipe.MenuItemID != nil && *recipe.MenuItemID != "" {
			recipeIndexByMenuItemID[*recipe.MenuItemID] = recipe
		}
	}

	// 2. Загружаем данные из старой системы PizzaRecipe
	var pizzaRecipes []models.PizzaRecipe
	if err := ms.db.Where("is_active = ?", true).Find(&pizzaRecipes).Error; err != nil {
		return err
	}

	// 3. Создаем НОВЫЕ мапы (не трогаем старые)
	// ВАЖНО: Показываем только пиццы, у которых есть Recipe в новой системе
	// Это гарантирует, что ингредиенты загружаются из номенклатуры, а не из устаревших JSON
	pizzasMap := make(map[string]models.Pizza)
	skippedCount := 0

	for _, pizzaRecipe := range pizzaRecipes {
		// Ищем Recipe в новой системе по имени (case-insensitive)
		recipeKey := strings.ToLower(pizzaRecipe.Name)
		recipeModel, found := recipeIndexByName[recipeKey]

		if !found {
			// Рецепт не найден в новой системе - ПРОПУСКАЕМ эту пиццу
			// Она не будет отображаться в меню до тех пор, пока не будет создан Recipe
			log.Printf("⚠️ Пицца '%s' пропущена: Recipe не найден в новой системе. Создайте Recipe для отображения в меню.", pizzaRecipe.Name)
			skippedCount++
			continue
		}

		// Найден рецепт в новой системе, загружаем ингредиенты из номенклатуры
		ingredientNames := getIngredientComposition(recipeModel.Ingredients)
		optionalIngredients := getOptionalIngredients(recipeModel.Ingredients)
		variants := variantsByRecipeID[recipeModel.ID]

		// Парсим старые данные для обратной совместимости (если нужно)
		var ingredients []string
		var ingredientAmounts map[string]int
		if err := json.Unmarshal([]byte(pizzaRecipe.Ingredients), &ingredients); err != nil {
			log.Printf("⚠️ Ошибка парсинга ингредиентов для %s: %v", pizzaRecipe.Name, err)
			ingredients = []string{}
		}
		if err := json.Unmarshal([]byte(pizzaRecipe.IngredientAmounts), &ingredientAmounts); err != nil {
			log.Printf("⚠️ Ошибка парсинга дозировок для %s: %v", pizzaRecipe.Name, err)
			ingredientAmounts = make(map[string]int)
		}

		// Ищем image_url / цену / состав / категорию в номенклатуре по имени блюда (или по MenuItemID рецепта)
		var nomItem models.NomenclatureItem
		imageURL := ""
		description := ""
		composition := ""
		categoryName := ""
		var weightGrams float64
		price := pizzaRecipe.Price
		if recipeModel.MenuItemID != nil && *recipeModel.MenuItemID != "" {
			if err := ms.db.Where("id = ? AND deleted_at IS NULL", *recipeModel.MenuItemID).First(&nomItem).Error; err == nil {
				imageURL, description, composition = nomItem.ImageURL, nomItem.Description, nomItem.Composition
				categoryName = nomItem.CategoryName
				weightGrams = nomItem.WeightGrams
				if nomItem.LastPrice > 0 {
					price = int(nomItem.LastPrice)
				}
			}
		}
		if imageURL == "" && description == "" {
			_ = ms.db.Where("name = ? AND is_saleable = ?", pizzaRecipe.Name, true).First(&nomItem).Error
			imageURL, description, composition = nomItem.ImageURL, nomItem.Description, nomItem.Composition
			if categoryName == "" {
				categoryName = nomItem.CategoryName
			}
			if weightGrams == 0 {
				weightGrams = nomItem.WeightGrams
			}
			if price == 0 && nomItem.LastPrice > 0 {
				price = int(nomItem.LastPrice)
			}
		}
		if categoryName == "" {
			categoryName = "Прочее"
		}

		// Авто-расчёт КБЖУ из ингредиентов рецепта
		nutr := calculateNutrition(recipeModel.Ingredients)
		// Если в номенклатуре явно задан вес порции — используем его
		if weightGrams > 0 {
			nutr.WeightGrams = weightGrams
		}

		pizzasMap[pizzaRecipe.Name] = models.Pizza{
			Name:                pizzaRecipe.Name,
			Price:               price,
			Ingredients:         ingredients,
			IngredientAmounts:   ingredientAmounts,
			IngredientNames:     ingredientNames,
			OptionalIngredients: optionalIngredients,
			ImageURL:            imageURL,
			Description:         description,
			Composition:         composition,
			WeightGrams:         nutr.WeightGrams,
			CaloriesTotal:       nutr.CaloriesTotal,
			ProteinTotal:        nutr.ProteinTotal,
			FatTotal:            nutr.FatTotal,
			CarbsTotal:          nutr.CarbsTotal,
			CaloriesPer100g:     nutr.CaloriesPer100g,
			ProteinPer100g:      nutr.ProteinPer100g,
			FatPer100g:          nutr.FatPer100g,
			CarbsPer100g:        nutr.CarbsPer100g,
			Variants:            variants,
			RecipeID:            recipeModel.ID,
			Category:            categoryName,
		}

		log.Printf("✅ Загружена пицца '%s': %d ингредиентов из номенклатуры", pizzaRecipe.Name, len(ingredientNames))
	}

	if skippedCount > 0 {
		log.Printf("⚠️ Пропущено пицц без Recipe: %d. Создайте Recipe для этих пицц, чтобы они отображались в меню.", skippedCount)
	}

	// 3b. Добавляем в меню блюда из Recipe + Nomenclature, для которых нет записи в pizza_recipes
	// (блюда, созданные технологом и опубликованные в «Публикация в меню»)
	var nomenclatureIDs []string
	for i := range allRecipes {
		if allRecipes[i].MenuItemID != nil && *allRecipes[i].MenuItemID != "" {
			nomenclatureIDs = append(nomenclatureIDs, *allRecipes[i].MenuItemID)
		}
	}
	nomenclatureByID := make(map[string]models.NomenclatureItem)
	if len(nomenclatureIDs) > 0 {
		var nomenclatures []models.NomenclatureItem
		if err := ms.db.Where("id IN ?", nomenclatureIDs).Find(&nomenclatures).Error; err == nil {
			for i := range nomenclatures {
				nomenclatureByID[nomenclatures[i].ID] = nomenclatures[i]
			}
		}
	}
	for i := range allRecipes {
		recipe := &allRecipes[i]
		// Конструктор «Своя пицца» не добавляем в общий список блюд — только во вкладку «Своя пицца» (данные из GET /custom-pizza/builder-config)
		if recipe.IsCustomBuilder {
			continue
		}
		if _, exists := pizzasMap[recipe.Name]; exists {
			continue
		}
		price := 0
		imageURL := ""
		description := ""
		composition := ""
		categoryName := ""
		var weightGrams float64
		if recipe.MenuItemID != nil {
			if nom, ok := nomenclatureByID[*recipe.MenuItemID]; ok {
				if nom.LastPrice > 0 {
					price = int(nom.LastPrice)
				}
				imageURL = nom.ImageURL
				description = nom.Description
				composition = nom.Composition
				categoryName = nom.CategoryName
				weightGrams = nom.WeightGrams
			}
		}
		if categoryName == "" {
			categoryName = "Прочее"
		}
		ingredientNames := getIngredientComposition(recipe.Ingredients)
		optionalIngredients := getOptionalIngredients(recipe.Ingredients)
		variants := variantsByRecipeID[recipe.ID]

		// Авто-расчёт КБЖУ из ингредиентов рецепта
		nutr := calculateNutrition(recipe.Ingredients)
		if weightGrams > 0 {
			nutr.WeightGrams = weightGrams
		}

		pizzasMap[recipe.Name] = models.Pizza{
			Name:                recipe.Name,
			Price:               price,
			Ingredients:         []string{},
			IngredientAmounts:   make(map[string]int),
			IngredientNames:     ingredientNames,
			OptionalIngredients: optionalIngredients,
			ImageURL:            imageURL,
			Description:         description,
			Composition:         composition,
			WeightGrams:         nutr.WeightGrams,
			CaloriesTotal:       nutr.CaloriesTotal,
			ProteinTotal:        nutr.ProteinTotal,
			FatTotal:            nutr.FatTotal,
			CarbsTotal:          nutr.CarbsTotal,
			CaloriesPer100g:     nutr.CaloriesPer100g,
			ProteinPer100g:      nutr.ProteinPer100g,
			FatPer100g:          nutr.FatPer100g,
			CarbsPer100g:        nutr.CarbsPer100g,
			Variants:            variants,
			RecipeID:            recipe.ID,
			Category:            categoryName,
			IsCustomBuilder:     recipe.IsCustomBuilder,
		}
		log.Printf("✅ Добавлена в меню из Recipe (без pizza_recipes): '%s', цена %d ₽", recipe.Name, price)
	}

	// Допы по пиццам: технолог настраивает в «Допы» (pizza_extras). Подставляем разрешённые допы в каждую пиццу.
	var pizzaExtrasRows []models.PizzaExtra
	if err := ms.db.Preload("Extra").Order("pizza_name, display_order ASC, id ASC").Find(&pizzaExtrasRows).Error; err == nil {
		allowedByPizza := make(map[string][]string)
		for _, pe := range pizzaExtrasRows {
			if pe.Extra.Name != "" {
				allowedByPizza[pe.PizzaName] = append(allowedByPizza[pe.PizzaName], pe.Extra.Name)
			}
		}
		for name := range pizzasMap {
			p := pizzasMap[name]
			p.AllowedExtras = allowedByPizza[name]
			pizzasMap[name] = p
		}
	}

	// Загружаем наборы
	var setsDB []models.PizzaSetDB
	if err := ms.db.Where("is_active = ?", true).Find(&setsDB).Error; err != nil {
		return err
	}

	setsMap := make(map[string]models.PizzaSet)
	for _, setDB := range setsDB {
		var pizzas []string
		if err := json.Unmarshal([]byte(setDB.Pizzas), &pizzas); err != nil {
			log.Printf("⚠️ Ошибка парсинга пицц для набора %s: %v", setDB.Name, err)
			pizzas = []string{}
		}

		setsMap[setDB.Name] = models.PizzaSet{
			Name:        setDB.Name,
			Description: setDB.Description,
			Pizzas:      pizzas,
			Price:       setDB.Price,
		}
	}

	// Загружаем допы (цена из номенклатуры, если привязана — для наценки в «Публикация меню»)
	var extrasDB []models.ExtraDB
	if err := ms.db.Where("is_active = ?", true).Find(&extrasDB).Error; err != nil {
		return err
	}

	extrasMap := make(map[string]models.Extra)
	extrasMapByID := make(map[uint]models.Extra)
	for _, extraDB := range extrasDB {
		price := extraDB.Price
		var imageURL string
		if extraDB.NomenclatureID != nil && *extraDB.NomenclatureID != "" {
			var nom models.NomenclatureItem
			if err := ms.db.Select("last_price", "image_url").Where("id = ?", *extraDB.NomenclatureID).First(&nom).Error; err == nil {
				if nom.LastPrice > 0 {
					price = int(nom.LastPrice)
				}
				imageURL = nom.ImageURL
			}
		}
		extra := models.Extra{
			ID:       extraDB.ID,
			Name:     extraDB.Name,
			Price:    price,
			ImageURL: imageURL,
		}
		extrasMap[extraDB.Name] = extra
		extrasMapByID[extraDB.ID] = extra
	}

	// 3. Атомарно заменяем глобальные мапы (быстрая операция под мьютексом)
	models.SetPizzas(pizzasMap)
	models.SetSets(setsMap)
	models.SetExtras(extrasMap)

	// 4. Обновляем время последнего обновления
	ms.mu.Lock()
	ms.lastUpdate = time.Now()
	ms.mu.Unlock()

	log.Printf("✅ Меню обновлено из БД: %d пицц (только с Recipe), %d наборов, %d допов",
		len(pizzasMap), len(setsMap), len(extrasMap))

	return nil
}

// StartAutoReload запускает автоматическое обновление меню
// Использует Redis Pub/Sub для мгновенного обновления + таймер как fallback
func (ms *MenuService) StartAutoReload() {
	// 1. Redis Pub/Sub для мгновенного обновления (Level: Senior)
	if ms.redisUtil != nil {
		go ms.startPubSubListener()
		log.Println("📡 Redis Pub/Sub для меню запущен (мгновенное обновление)")
	}

	// 2. Таймер как fallback (на случай если Redis недоступен)
	go func() {
		ticker := time.NewTicker(ms.updateInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				if err := ms.LoadMenu(); err != nil {
					log.Printf("⚠️ Ошибка автообновления меню: %v", err)
				}
			case <-ms.stopPubSub:
				return
			}
		}
	}()
	log.Println("🔄 Fallback автообновление меню запущено (каждые 5 минут)")
}

// startPubSubListener слушает Redis канал для мгновенного обновления меню
func (ms *MenuService) startPubSubListener() {
	if ms.redisUtil == nil {
		return
	}

	ch, closeFn := ms.redisUtil.Subscribe(MenuUpdateChannel)
	defer func() {
		if err := closeFn(); err != nil {
			log.Printf("⚠️ Ошибка закрытия Pub/Sub: %v", err)
		}
	}()

	log.Printf("👂 Слушаем канал Redis: %s", MenuUpdateChannel)

	for {
		select {
		case msg, ok := <-ch:
			if !ok {
				// Канал закрыт, пытаемся переподписаться
				log.Println("⚠️ Pub/Sub канал закрыт, переподписываемся...")
				ch, closeFn = ms.redisUtil.Subscribe(MenuUpdateChannel)
				continue
			}
			if msg != nil {
				log.Printf("🔔 Получено событие обновления меню из Redis: %s", msg.Payload)
				if err := ms.LoadMenu(); err != nil {
					log.Printf("⚠️ Ошибка обновления меню по Pub/Sub: %v", err)
				} else {
					log.Println("✅ Меню обновлено мгновенно через Redis Pub/Sub")
				}
			}
		case <-ms.stopPubSub:
			log.Println("🛑 Остановка Pub/Sub listener для меню")
			return
		}
	}
}

// PublishUpdate публикует событие обновления меню в Redis (для админки)
func (ms *MenuService) PublishUpdate() error {
	if ms.redisUtil == nil {
		return nil // Если Redis нет, просто обновляем локально
	}
	return ms.redisUtil.Publish(MenuUpdateChannel, "now")
}

// ForceReload принудительно обновляет меню (для админ-эндпоинта)
func (ms *MenuService) ForceReload() error {
	return ms.LoadMenu()
}

// GetLastUpdate возвращает время последнего обновления
func (ms *MenuService) GetLastUpdate() time.Time {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	return ms.lastUpdate
}
