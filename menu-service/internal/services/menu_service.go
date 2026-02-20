package services

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"zephyrvpn/menu-service/internal/models"
	"zephyrvpn/menu-service/internal/utils"
	"gorm.io/gorm"
)

// MenuService управляет загрузкой и кэшированием меню
type MenuService struct {
	db        *gorm.DB
	redisUtil *utils.RedisClient
	cacheTTL  time.Duration
}

// NewMenuService создает новый сервис меню
func NewMenuService(db *gorm.DB, redisUtil *utils.RedisClient, cacheTTLMinutes int) *MenuService {
	return &MenuService{
		db:        db,
		redisUtil: redisUtil,
		cacheTTL:  time.Duration(cacheTTLMinutes) * time.Minute,
	}
}

// GetMenu возвращает полное меню (с кэшированием)
func (ms *MenuService) GetMenu(ctx context.Context) (*models.Menu, error) {
	// 1. Пробуем получить из кэша
	if ms.redisUtil != nil {
		cached, err := ms.redisUtil.Get("menu:full")
		if err == nil && cached != "" {
			var menu models.Menu
			if err := json.Unmarshal([]byte(cached), &menu); err == nil {
				log.Println("✅ Menu loaded from cache")
				return &menu, nil
			}
		}
	}

	// 2. Загружаем из БД
	menu, err := ms.loadMenuFromDB(ctx)
	if err != nil {
		return nil, err
	}

	// 3. Сохраняем в кэш
	if ms.redisUtil != nil {
		menuJSON, err := json.Marshal(menu)
		if err == nil {
			ms.redisUtil.Set("menu:full", string(menuJSON), ms.cacheTTL)
			log.Println("✅ Menu cached")
		}
	}

	return menu, nil
}

// GetPizzas возвращает только пиццы
func (ms *MenuService) GetPizzas(ctx context.Context) ([]models.Pizza, error) {
	menu, err := ms.GetMenu(ctx)
	if err != nil {
		return nil, err
	}
	return menu.Pizzas, nil
}

// GetExtras возвращает только допы
func (ms *MenuService) GetExtras(ctx context.Context) ([]models.Extra, error) {
	menu, err := ms.GetMenu(ctx)
	if err != nil {
		return nil, err
	}
	return menu.Extras, nil
}

// GetSets возвращает только наборы
func (ms *MenuService) GetSets(ctx context.Context) ([]models.PizzaSet, error) {
	menu, err := ms.GetMenu(ctx)
	if err != nil {
		return nil, err
	}
	return menu.Sets, nil
}

// InvalidateCache очищает кэш меню (вызывается при обновлении)
func (ms *MenuService) InvalidateCache() error {
	if ms.redisUtil != nil {
		return ms.redisUtil.Del("menu:full", "menu:pizzas", "menu:extras", "menu:sets")
	}
	return nil
}

// ForceReload принудительно перезагружает меню из БД и обновляет кеш
func (ms *MenuService) ForceReload(ctx context.Context) error {
	// Очищаем кеш
	if err := ms.InvalidateCache(); err != nil {
		log.Printf("⚠️ Ошибка очистки кеша: %v", err)
	}
	
	// Загружаем из БД
	menu, err := ms.loadMenuFromDB(ctx)
	if err != nil {
		return err
	}
	
	// Сохраняем в кеш
	if ms.redisUtil != nil {
		menuJSON, err := json.Marshal(menu)
		if err == nil {
			ms.redisUtil.Set("menu:full", string(menuJSON), ms.cacheTTL)
			log.Println("✅ Menu reloaded and cached")
		}
	}
	
	return nil
}

// loadMenuFromDB загружает меню из БД
func (ms *MenuService) loadMenuFromDB(ctx context.Context) (*models.Menu, error) {
	if ms.db == nil {
		// Возвращаем пустое меню, если БД недоступна
		return &models.Menu{
			Pizzas:      []models.Pizza{},
			Extras:      []models.Extra{},
			Sets:        []models.PizzaSet{},
			LastUpdated: time.Now().Format(time.RFC3339),
		}, nil
	}

	menu := &models.Menu{
		LastUpdated: time.Now().Format(time.RFC3339),
	}

	// Загружаем пиццы из recipes (где название содержит "Пицца" или "пицца")
	var pizzaRecipes []struct {
		ID        string `gorm:"column:id"`
		Name      string `gorm:"column:name"`
		IsActive  bool   `gorm:"column:is_active"`
	}

	if err := ms.db.WithContext(ctx).Table("recipes").
		Where("is_active = ? AND (name ILIKE '%пицца%' OR name ILIKE '%Пицца%')", true).
		Find(&pizzaRecipes).Error; err != nil {
		log.Printf("⚠️ Ошибка загрузки recipes (пиццы): %v", err)
	} else {
		log.Printf("📋 Загружено %d пицц из recipes", len(pizzaRecipes))
	}

	// Загружаем ингредиенты для каждой пиццы из recipe_ingredients
	for _, pr := range pizzaRecipes {
		// Загружаем ингредиенты для этой пиццы
		var recipeIngredients []struct {
			IngredientName string  `gorm:"column:ingredient_name"`
			NetQuantity    float64 `gorm:"column:net_quantity"`
		}

		// JOIN с nomenclature_items для получения названий ингредиентов
		if err := ms.db.WithContext(ctx).
			Table("recipe_ingredients ri").
			Select("COALESCE(ni.name, '') as ingredient_name, ri.net_quantity").
			Joins("LEFT JOIN nomenclature_items ni ON ri.nomenclature_id = ni.id").
			Where("ri.recipe_id = ?", pr.ID).
			Find(&recipeIngredients).Error; err != nil {
			log.Printf("⚠️ Ошибка загрузки ингредиентов для %s: %v", pr.Name, err)
		}

		// Формируем списки ингредиентов
		var ingredients []string
		ingredientAmounts := make(map[string]int)

		for _, ing := range recipeIngredients {
			if ing.IngredientName != "" {
				ingredients = append(ingredients, ing.IngredientName)
				ingredientAmounts[ing.IngredientName] = int(ing.NetQuantity)
			}
		}

		// Получаем цену из product_variants (берем минимальную цену или первую доступную)
		var price int
		var variantPrice struct {
			Price int `gorm:"column:price"`
		}
		if err := ms.db.WithContext(ctx).
			Table("product_variants").
			Select("MIN(price) as price").
			Where("recipe_id = ? AND is_active = ?", pr.ID, true).
			First(&variantPrice).Error; err == nil {
			price = variantPrice.Price
		} else {
			// Fallback: используем base_price из recipes
			var recipeBasePrice struct {
				BasePrice int64 `gorm:"column:base_price"`
			}
			if err := ms.db.WithContext(ctx).
				Table("recipes").
				Select("base_price").
				Where("id = ?", pr.ID).
				First(&recipeBasePrice).Error; err == nil {
				price = int(recipeBasePrice.BasePrice)
			}
		}

		menu.Pizzas = append(menu.Pizzas, models.Pizza{
			Name:              pr.Name,
			Price:             price,
			Ingredients:       ingredients,
			IngredientAmounts: ingredientAmounts,
			IsAvailable:       pr.IsActive,
		})
	}

	// Загружаем допы из extras (не pizza_extras - это таблица связи!)
	var extrasDB []struct {
		ID       uint   `gorm:"column:id"`
		Name     string `gorm:"column:name"`
		Price    int    `gorm:"column:price"`
		IsActive bool   `gorm:"column:is_active"`
	}

	if err := ms.db.WithContext(ctx).Table("extras").
		Where("is_active = ?", true).
		Find(&extrasDB).Error; err != nil {
		log.Printf("⚠️ Ошибка загрузки extras: %v", err)
	} else {
		log.Printf("📋 Загружено %d допов из extras", len(extrasDB))
	}

	for _, e := range extrasDB {
		menu.Extras = append(menu.Extras, models.Extra{
			ID:          e.ID,
			Name:        e.Name,
			Price:       e.Price,
			IsAvailable: e.IsActive,
		})
	}

	// Загружаем наборы
	var setsDB []struct {
		Name        string `gorm:"column:name"`
		Description string `gorm:"column:description"`
		Pizzas      string `gorm:"column:pizzas"`
		Price       int    `gorm:"column:price"`
		IsActive    bool   `gorm:"column:is_active"`
	}

	if err := ms.db.WithContext(ctx).Table("pizza_sets").
		Where("is_active = ?", true).
		Find(&setsDB).Error; err != nil {
		log.Printf("⚠️ Ошибка загрузки pizza_sets: %v", err)
	}

	for _, s := range setsDB {
		var pizzas []string
		if s.Pizzas != "" {
			if err := json.Unmarshal([]byte(s.Pizzas), &pizzas); err != nil {
				log.Printf("⚠️ Ошибка парсинга pizzas для набора %s: %v", s.Name, err)
				pizzas = []string{}
			}
		}

		var items []models.PizzaItem
		for _, p := range pizzas {
			items = append(items, models.PizzaItem{
				PizzaName: p,
				Quantity:  1,
			})
		}

		menu.Sets = append(menu.Sets, models.PizzaSet{
			Name:        s.Name,
			Description: s.Description,
			Price:       s.Price,
			Items:       items,
			IsAvailable: s.IsActive,
		})
	}

	log.Printf("✅ Menu loaded from DB: %d pizzas, %d extras, %d sets",
		len(menu.Pizzas), len(menu.Extras), len(menu.Sets))

	return menu, nil
}

