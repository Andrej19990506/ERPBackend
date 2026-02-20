package main

import (
	"log"
	"time"

	"zephyrvpn/server/internal/config"
	"zephyrvpn/server/internal/database"
	"zephyrvpn/server/internal/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Скрипт для создания тестовых данных для проверки системы управления производством
func main() {
	log.Println("🌱 Начинаем заполнение тестовых данных для системы производства...")

	// Подключаемся к БД
	cfg := config.Load()
	db, err := database.ConnectPostgres(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("❌ Ошибка подключения к БД: %v", err)
	}
	defer database.ClosePostgres(db)

	log.Println("✅ Подключение к БД установлено")

	// Получаем первый филиал
	var branch models.Branch
	if err := db.First(&branch).Error; err != nil {
		log.Fatalf("❌ Филиал не найден: %v", err)
	}
	log.Printf("✅ Используем филиал: %s (ID: %s)", branch.Name, branch.ID)

	// ================================================
	// ШАГ 1: Создаем категории
	// ================================================
	log.Println("\n📁 Создание категорий...")

	categoryMeat := createCategory(db, "Мясо", "#ef4444", 15.0)
	categoryVegetables := createCategory(db, "Овощи и фрукты", "#22c55e", 10.0)
	categoryBakery := createCategory(db, "Выпечка", "#f59e0b", 5.0)
	categorySauces := createCategory(db, "Соусы и специи", "#8b5cf6", 2.0)

	// ================================================
	// ШАГ 2: Создаем сырье (RAW)
	// ================================================
	log.Println("\n🥩 Создание сырья...")

	// Овощи
	onion := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-VEG-001",
		Name:             "Лук репчатый",
		CategoryID:       &categoryVegetables.ID,
		CategoryName:     categoryVegetables.Name,
		CategoryColor:    categoryVegetables.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		GrossWeight:      1000, // 1кг брутто
		NetWeight:        850,  // 850г нетто (после чистки)
		YieldPercentage:  85.0,
		MinStockLevel:    2000,
		StorageZone:      "dry_storage",
		LastPrice:        60, // 60₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	tomato := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-VEG-002",
		Name:             "Томаты свежие",
		CategoryID:       &categoryVegetables.ID,
		CategoryName:     categoryVegetables.Name,
		CategoryColor:    categoryVegetables.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		GrossWeight:      1000,
		NetWeight:        900, // 10% потери
		YieldPercentage:  90.0,
		MinStockLevel:    3000,
		StorageZone:      "fridge",
		LastPrice:        120, // 120₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	lettuce := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-VEG-003",
		Name:             "Салат листовой",
		CategoryID:       &categoryVegetables.ID,
		CategoryName:     categoryVegetables.Name,
		CategoryColor:    categoryVegetables.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		GrossWeight:      1000,
		NetWeight:        700, // 30% потери (обрезка корней и т.п.)
		YieldPercentage:  70.0,
		MinStockLevel:    1000,
		StorageZone:      "fridge",
		LastPrice:        200, // 200₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	// Выпечка
	pizzaDough := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-BAKERY-001",
		Name:             "Тесто для пиццы",
		CategoryID:       &categoryBakery.ID,
		CategoryName:     categoryBakery.Name,
		CategoryColor:    categoryBakery.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		UnitWeight:       300, // 300г тесто на одну пиццу
		MinStockLevel:    5000,
		StorageZone:      "dry_storage",
		LastPrice:        120, // 120₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	mozzarella := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-DAIRY-001",
		Name:             "Сыр Моцарелла",
		CategoryID:       &categoryMeat.ID,
		CategoryName:     categoryMeat.Name,
		CategoryColor:    categoryMeat.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		MinStockLevel:    2000,
		StorageZone:      "fridge",
		LastPrice:        900, // 900₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	// Соусы
	tomatoSauce := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-SAUCE-001",
		Name:             "Томатный соус для пиццы",
		CategoryID:       &categorySauces.ID,
		CategoryName:     categorySauces.Name,
		CategoryColor:    categorySauces.Color,
		ItemType:         "RAW",
		BaseUnit:         "ml",
		InboundUnit:      "l",
		ProductionUnit:   "ml",
		ConversionFactor: 1000,
		MinStockLevel:    500,
		StorageZone:      "dry_storage",
		LastPrice:        350, // 350₽/л
		IsActive:         true,
		HasRecipe:        false,
	})

	salt := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-SPICE-001",
		Name:             "Соль поваренная",
		CategoryID:       &categorySauces.ID,
		CategoryName:     categorySauces.Name,
		CategoryColor:    categorySauces.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		MinStockLevel:    500,
		StorageZone:      "dry_storage",
		LastPrice:        30, // 30₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	pepper := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-SPICE-002",
		Name:             "Перец черный молотый",
		CategoryID:       &categorySauces.ID,
		CategoryName:     categorySauces.Name,
		CategoryColor:    categorySauces.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		MinStockLevel:    200,
		StorageZone:      "dry_storage",
		LastPrice:        1200, // 1200₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	mayonnaise := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-SAUCE-002",
		Name:             "Майонез",
		CategoryID:       &categorySauces.ID,
		CategoryName:     categorySauces.Name,
		CategoryColor:    categorySauces.Color,
		ItemType:         "RAW",
		BaseUnit:         "ml",
		InboundUnit:      "l",
		ProductionUnit:   "ml",
		ConversionFactor: 1000,
		MinStockLevel:    1000,
		StorageZone:      "fridge",
		LastPrice:        280, // 280₽/л
		IsActive:         true,
		HasRecipe:        false,
	})

	ketchup := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-SAUCE-003",
		Name:             "Кетчуп Heinz",
		CategoryID:       &categorySauces.ID,
		CategoryName:     categorySauces.Name,
		CategoryColor:    categorySauces.Color,
		ItemType:         "RAW",
		BaseUnit:         "ml",
		InboundUnit:      "l",
		ProductionUnit:   "ml",
		ConversionFactor: 1000,
		MinStockLevel:    500,
		StorageZone:      "dry_storage",
		LastPrice:        350, // 350₽/л
		IsActive:         true,
		HasRecipe:        false,
	})

	garlic := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-VEG-004",
		Name:             "Чеснок",
		CategoryID:       &categoryVegetables.ID,
		CategoryName:     categoryVegetables.Name,
		CategoryColor:    categoryVegetables.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		GrossWeight:      1000, // 1кг брутто
		NetWeight:        900,  // 900г нетто (после чистки)
		YieldPercentage:  90.0,
		MinStockLevel:    500,
		StorageZone:      "dry_storage",
		LastPrice:        400, // 400₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	// ================================================
	// ШАГ 3: Создаем ПОЛУФАБРИКАТ (Соус Классический)
	// ================================================
	log.Println("\n🧂 Создание полуфабриката: Соус Классический...")

	classicSauce := createNomenclature(db, models.NomenclatureItem{
		SKU:              "SFG-SAUCE-001",
		Name:             "Соус Классический для пиццы",
		CategoryID:       &categorySauces.ID,
		CategoryName:     categorySauces.Name,
		CategoryColor:    categorySauces.Color,
		ItemType:         "SEMI_FINISHED",
		BaseUnit:         "ml",
		InboundUnit:      "ml",
		ProductionUnit:   "ml",
		ConversionFactor: 1,
		MinStockLevel:    500,
		StorageZone:      "fridge",
		IsActive:         true,
		HasRecipe:        true, // У полуфабриката есть рецепт
	})

	// Создаем рецепт для соуса
	sauceRecipe := createRecipe(db, models.Recipe{
		Name:           "Соус Классический (полуфабрикат)",
		Description:    "Фирменный соус из майонеза, кетчупа, чеснока и специй",
		MenuItemID:     &classicSauce.ID, // Привязываем к номенклатуре полуфабриката
		PortionSize:    200,              // 200мл готового соуса
		Unit:           "ml",
		IsSemiFinished: true,
		IsActive:       true,
	})

	// Ингредиенты для соуса (уровень вложенности 0)
	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:       sauceRecipe.ID,
		NomenclatureID: &mayonnaise.ID,
		GrossQuantity:  100,
		NetQuantity:    100,
		Unit:           "ml",
		NestingLevel:   0,
		SortOrder:      1,
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:       sauceRecipe.ID,
		NomenclatureID: &ketchup.ID,
		GrossQuantity:  80,
		NetQuantity:    80,
		Unit:           "ml",
		NestingLevel:   0,
		SortOrder:      2,
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:        sauceRecipe.ID,
		NomenclatureID:  &garlic.ID,
		GrossQuantity:   15, // 15г брутто
		NetQuantity:     13, // 13г нетто (чистка, потери 13%)
		Unit:            "g",
		WastePercentage: 13.0,
		NestingLevel:    0,
		SortOrder:       3,
		ProcessingNotes: "Мелко измельчить",
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:       sauceRecipe.ID,
		NomenclatureID: &pepper.ID,
		GrossQuantity:  2,
		NetQuantity:    2,
		Unit:           "g",
		NestingLevel:   0,
		SortOrder:      4,
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:       sauceRecipe.ID,
		NomenclatureID: &salt.ID,
		GrossQuantity:  3,
		NetQuantity:    3,
		Unit:           "g",
		NestingLevel:   0,
		SortOrder:      5,
	})

	// ================================================
	// ШАГ 4: Создаем дополнительное сырье для пиццы
	// ================================================
	log.Println("\n🍕 Создание дополнительных ингредиентов для пиццы...")

	pepperoni := createNomenclature(db, models.NomenclatureItem{
		SKU:              "RAW-MEAT-002",
		Name:             "Пепперони",
		CategoryID:       &categoryMeat.ID,
		CategoryName:     categoryMeat.Name,
		CategoryColor:    categoryMeat.Color,
		ItemType:         "RAW",
		BaseUnit:         "g",
		InboundUnit:      "kg",
		ProductionUnit:   "g",
		ConversionFactor: 1000,
		MinStockLevel:    2000,
		StorageZone:      "fridge",
		LastPrice:        650, // 650₽/кг
		IsActive:         true,
		HasRecipe:        false,
	})

	// ================================================
	// ШАГ 5: Создаем ГОТОВОЕ ИЗДЕЛИЕ (пицца)
	// ================================================
	log.Println("\n🍕 Создание готового изделия: Пицца Классическая...")

	pizza := createNomenclature(db, models.NomenclatureItem{
		SKU:              "FIN-PIZZA-001",
		Name:             "Пицца Классическая",
		CategoryID:       &categoryBakery.ID,
		CategoryName:     categoryBakery.Name,
		CategoryColor:    categoryBakery.Color,
		ItemType:         "FINISHED",
		BaseUnit:         "pcs",
		InboundUnit:      "pcs",
		ProductionUnit:   "pcs",
		ConversionFactor: 1,
		UnitWeight:       600, // 600г готовая пицца
		MinStockLevel:    5,
		StorageZone:      "freezer",
		IsActive:         true,
		HasRecipe:        true,
		IsSaleable:       false, // НЕ опубликовано, менеджер должен установить цену и опубликовать
		IsReadyForSale:   false, // Будет true после публикации менеджером
	})

	// Создаем рецепт для пиццы
	pizzaRecipe := createRecipe(db, models.Recipe{
		Name:            "Пицца Классическая",
		Description:     "Классическая пицца с фирменным соусом, пепперони, моцареллой, томатами и луком",
		MenuItemID:      &pizza.ID,
		PortionSize:     1,
		Unit:            "pcs",
		IsSemiFinished:  false,
		IsActive:        true,
		InstructionText: "1. Раскатать тесто\n2. Нанести Соус Классический (полуфабрикат)\n3. Добавить моцареллу\n4. Добавить пепперони, томаты, лук\n5. Выпекать 15 минут при 250°C",
	})

	// Ингредиенты для пиццы (уровень 0)
	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:       pizzaRecipe.ID,
		NomenclatureID: &pizzaDough.ID,
		GrossQuantity:  300,
		NetQuantity:    300,
		Unit:           "g",
		NestingLevel:   0,
		SortOrder:      1,
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:       pizzaRecipe.ID,
		NomenclatureID: &classicSauce.ID, // ВЛОЖЕННЫЙ ПОЛУФАБРИКАТ!
		GrossQuantity:  80,
		NetQuantity:    80,
		Unit:           "ml",
		NestingLevel:   0, // Прямой ингредиент пиццы
		SortOrder:      2,
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:       pizzaRecipe.ID,
		NomenclatureID: &mozzarella.ID,
		GrossQuantity:  150,
		NetQuantity:    150,
		Unit:           "g",
		NestingLevel:   0,
		SortOrder:      3,
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:       pizzaRecipe.ID,
		NomenclatureID: &pepperoni.ID,
		GrossQuantity:  100,
		NetQuantity:    100,
		Unit:           "g",
		NestingLevel:   0,
		SortOrder:      4,
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:        pizzaRecipe.ID,
		NomenclatureID:  &tomato.ID,
		GrossQuantity:   80, // 80г брутто
		NetQuantity:     70, // 70г нетто (потери 12%)
		Unit:            "g",
		WastePercentage: 12.0,
		NestingLevel:    0,
		SortOrder:       5,
		ProcessingNotes: "Нарезать кружками",
	})

	createRecipeIngredient(db, models.RecipeIngredient{
		RecipeID:        pizzaRecipe.ID,
		NomenclatureID:  &onion.ID,
		GrossQuantity:   50,
		NetQuantity:     40, // Потери 20%
		Unit:            "g",
		WastePercentage: 20.0,
		NestingLevel:    0,
		SortOrder:       6,
		ProcessingNotes: "Нарезать кольцами",
	})

	// ================================================
	// ШАГ 6: Создаем остатки на складе
	// ================================================
	log.Println("\n📦 Создание остатков на складе...")

	createStockBatch(db, branch.ID, pizzaDough.ID, 20000, 120) // 20кг теста
	createStockBatch(db, branch.ID, tomatoSauce.ID, 5000, 350) // 5л томатного соуса
	createStockBatch(db, branch.ID, mayonnaise.ID, 3000, 280)  // 3л майонеза
	createStockBatch(db, branch.ID, ketchup.ID, 2000, 350)     // 2л кетчупа
	createStockBatch(db, branch.ID, garlic.ID, 2000, 400)      // 2кг чеснока
	createStockBatch(db, branch.ID, mozzarella.ID, 8000, 900)  // 8кг моцареллы
	createStockBatch(db, branch.ID, pepperoni.ID, 5000, 650)   // 5кг пепперони
	createStockBatch(db, branch.ID, onion.ID, 10000, 60)       // 10кг лука
	createStockBatch(db, branch.ID, tomato.ID, 8000, 120)      // 8кг томатов
	createStockBatch(db, branch.ID, lettuce.ID, 5000, 200)     // 5кг салата
	createStockBatch(db, branch.ID, salt.ID, 1000, 30)         // 1кг соли
	createStockBatch(db, branch.ID, pepper.ID, 500, 1200)      // 500г перца

	// ================================================
	// ШАГ 7: Создаем запись в pizza_recipes (для меню)
	// ================================================
	log.Println("\n📋 Создание записи в pizza_recipes для отображения в меню...")

	pizzaRecipeDB := models.PizzaRecipe{
		Name:              "Пицца Классическая",
		Price:             0, // Цену установит менеджер через UI
		Ingredients:       `["Соус Классический","Моцарелла","Пепперони","Томаты","Лук"]`,
		IngredientAmounts: `{"Соус Классический":80,"Моцарелла":150,"Пепперони":100,"Томаты":70,"Лук":40}`,
		IsActive:          true,
	}
	if err := db.Create(&pizzaRecipeDB).Error; err != nil {
		log.Printf("⚠️ Ошибка создания pizza_recipe: %v", err)
	} else {
		log.Printf("  ✅ Pizza Recipe создан для меню: %s", pizzaRecipeDB.Name)
	}

	// ================================================
	// ГОТОВО!
	// ================================================
	log.Println("\n✅ Тестовые данные успешно созданы!")
	log.Println("\n📋 Созданные объекты:")
	log.Printf("   🥩 Сырье (RAW): 13 позиций (тесто, соусы, овощи, мясо, специи)")
	log.Printf("   🧂 Полуфабрикаты (SEMI_FINISHED): 1 позиция (Соус Классический)")
	log.Printf("   🍕 Готовые изделия (FINISHED): 1 позиция (Пицца Классическая)")
	log.Printf("   📦 Остатки: 12 партий на складе")
	log.Println("\n🧪 Теперь можно тестировать API:")
	log.Printf("   1. POST /api/v1/production/explode-recipe - расчет ингредиентов для %d пицц", 100)
	log.Printf("      (Проверит вложенный BOM: Пицца → Соус Классический → Майонез/Кетчуп/Чеснок/Специи)")
	log.Printf("   2. POST /api/v1/production/acts - создать акт производства")
	log.Printf("   3. POST /api/v1/production/acts/confirm - подтвердить и списать ингредиенты")
	log.Printf("\n   Pizza Recipe ID: %s", pizzaRecipe.ID)
	log.Printf("   Sauce Recipe ID: %s", sauceRecipe.ID)
	log.Printf("   Pizza Nomenclature ID: %s", pizza.ID)
	log.Printf("   Branch ID: %s", branch.ID)
}

func createCategory(db *gorm.DB, name, color string, defaultLossRate float64) models.NomenclatureCategory {
	category := models.NomenclatureCategory{
		ID:              uuid.New().String(),
		Name:            name,
		Color:           color,
		DefaultLossRate: defaultLossRate,
		AccountingType:  "hybrid",
	}
	if err := db.FirstOrCreate(&category, "name = ?", name).Error; err != nil {
		log.Printf("⚠️ Ошибка создания категории %s: %v", name, err)
	} else {
		log.Printf("  ✅ Категория: %s", name)
	}
	return category
}

func createNomenclature(db *gorm.DB, item models.NomenclatureItem) models.NomenclatureItem {
	item.ID = uuid.New().String()
	if err := db.Create(&item).Error; err != nil {
		log.Printf("⚠️ Ошибка создания номенклатуры %s: %v", item.Name, err)
	} else {
		log.Printf("  ✅ Номенклатура [%s]: %s (type: %s)", item.ItemType, item.Name, item.SKU)
	}
	return item
}

func createRecipe(db *gorm.DB, recipe models.Recipe) models.Recipe {
	recipe.ID = uuid.New().String()
	// Устанавливаем пустые JSON значения по умолчанию
	if recipe.StationIDs == "" {
		recipe.StationIDs = "[]" // Пустой JSON массив
	}
	if recipe.PhotoURLs == "" {
		recipe.PhotoURLs = "[]" // Пустой JSON массив
	}
	if err := db.Create(&recipe).Error; err != nil {
		log.Printf("⚠️ Ошибка создания рецепта %s: %v", recipe.Name, err)
	} else {
		log.Printf("  ✅ Рецепт: %s (ID: %s)", recipe.Name, recipe.ID[:8])
	}
	return recipe
}

func createRecipeIngredient(db *gorm.DB, ingredient models.RecipeIngredient) {
	ingredient.ID = uuid.New().String()
	if err := db.Create(&ingredient).Error; err != nil {
		log.Printf("⚠️ Ошибка добавления ингредиента: %v", err)
	}
}

func createStockBatch(db *gorm.DB, branchID, nomenclatureID string, quantity float64, costPerUnit float64) {
	// Получаем единицу товара
	var item models.NomenclatureItem
	db.First(&item, "id = ?", nomenclatureID)

	batch := models.StockBatch{
		ID:                uuid.New().String(),
		NomenclatureID:    nomenclatureID,
		BranchID:          branchID,
		Quantity:          quantity,
		RemainingQuantity: quantity,
		Unit:              item.BaseUnit,
		CostPerUnit:       costPerUnit,
		ExpiryAt:          timePtr(time.Now().AddDate(0, 0, 30)), // Срок годности 30 дней
		IsExpired:         false,
		Source:            "manual",
	}
	if err := db.Create(&batch).Error; err != nil {
		log.Printf("⚠️ Ошибка создания партии: %v", err)
	}
}

func timePtr(t time.Time) *time.Time {
	return &t
}
