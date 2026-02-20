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

	// Загружаем пиццы
	var pizzaRecipes []struct {
		Name             string `gorm:"column:name"`
		Price            int    `gorm:"column:price"`
		Ingredients      string `gorm:"column:ingredients"`
		IngredientAmounts string `gorm:"column:ingredient_amounts"`
		IsActive         bool   `gorm:"column:is_active"`
	}

	if err := ms.db.WithContext(ctx).Table("pizza_recipes").
		Where("is_active = ?", true).
		Find(&pizzaRecipes).Error; err != nil {
		log.Printf("⚠️ Ошибка загрузки pizza_recipes: %v", err)
	}

	for _, pr := range pizzaRecipes {
		var ingredients []string
		var ingredientAmounts map[string]int

		json.Unmarshal([]byte(pr.Ingredients), &ingredients)
		json.Unmarshal([]byte(pr.IngredientAmounts), &ingredientAmounts)

		menu.Pizzas = append(menu.Pizzas, models.Pizza{
			Name:              pr.Name,
			Price:             pr.Price,
			Ingredients:       ingredients,
			IngredientAmounts: ingredientAmounts,
			IsAvailable:       pr.IsActive,
		})
	}

	// Загружаем допы
	var extrasDB []struct {
		ID       uint   `gorm:"column:id"`
		Name     string `gorm:"column:name"`
		Price    int    `gorm:"column:price"`
		IsActive bool   `gorm:"column:is_active"`
	}

	if err := ms.db.WithContext(ctx).Table("pizza_extras").
		Where("is_active = ?", true).
		Find(&extrasDB).Error; err != nil {
		log.Printf("⚠️ Ошибка загрузки pizza_extras: %v", err)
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
		json.Unmarshal([]byte(s.Pizzas), &pizzas)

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

