package recipe

import (
	"log"
	"zephyrvpn/menu-service/internal/clients"
)

// RecipeService - бизнес-логика для работы с рецептами (технолог)
// Отвечает за:
// - Создание/обновление рецептов с ингредиентами
// - Расчет себестоимости (через inventory-service)
// - Валидацию ингредиентов
type RecipeService struct {
	repo         *RecipeRepository
	inventoryClient *clients.InventoryClient // gRPC клиент для расчета себестоимости
}

// NewRecipeService создает новый сервис рецептов
func NewRecipeService(repo *RecipeRepository, inventoryClient *clients.InventoryClient) *RecipeService {
	return &RecipeService{
		repo:            repo,
		inventoryClient: inventoryClient,
	}
}

// CreateRecipe создает новый рецепт с ингредиентами
// Вызывается технологом при создании техкарты
func (s *RecipeService) CreateRecipe(req *CreateRecipeRequest) (*Recipe, error) {
	// TODO: Реализовать создание рецепта
	// 1. Валидация ингредиентов
	// 2. Создание Recipe в БД
	// 3. Создание RecipeIngredient для каждого ингредиента
	// 4. Расчет себестоимости через inventory-service (если MenuItemID указан)
	// 5. Запись себестоимости в NomenclatureItem.LastPrice
	log.Println("📝 RecipeService.CreateRecipe: TODO - реализовать создание рецепта")
	return nil, nil
}

// UpdateRecipe обновляет рецепт
func (s *RecipeService) UpdateRecipe(recipeID string, req *UpdateRecipeRequest) (*Recipe, error) {
	// TODO: Реализовать обновление рецепта
	log.Println("📝 RecipeService.UpdateRecipe: TODO - реализовать обновление рецепта")
	return nil, nil
}

// GetRecipe возвращает рецепт по ID
func (s *RecipeService) GetRecipe(recipeID string) (*Recipe, error) {
	// TODO: Реализовать получение рецепта
	log.Println("📝 RecipeService.GetRecipe: TODO - реализовать получение рецепта")
	return nil, nil
}

// CalculatePrimeCost рассчитывает себестоимость рецепта через inventory-service
func (s *RecipeService) CalculatePrimeCost(recipeID, branchID string) (float64, error) {
	// TODO: Вызвать inventory-service через gRPC для расчета себестоимости
	log.Println("📝 RecipeService.CalculatePrimeCost: TODO - вызвать inventory-service")
	return 0, nil
}

// CreateRecipeRequest - запрос на создание рецепта
type CreateRecipeRequest struct {
	Name           string
	Description    string
	MenuItemID     *string // ID номенклатуры (если создается товар для продажи)
	IsSemiFinished bool    // true для полуфабрикатов
	Ingredients    []RecipeIngredientRequest
}

// UpdateRecipeRequest - запрос на обновление рецепта
type UpdateRecipeRequest struct {
	Name        *string
	Description *string
	Ingredients []RecipeIngredientRequest
}

// RecipeIngredientRequest - ингредиент в запросе
type RecipeIngredientRequest struct {
	NomenclatureID    *string  // ID номенклатуры (сырье)
	IngredientRecipeID *string // ID рецепта (полуфабрикат)
	NetQuantity      float64  // Количество нетто
	GrossQuantity    float64  // Количество брутто
	Unit             string   // Единица измерения
	IsOptional       bool     // Опциональный ингредиент
}

// Recipe - модель рецепта (будет скопирована из server/internal/models)
type Recipe struct {
	ID           string
	Name         string
	Description  string
	MenuItemID   *string
	IsSemiFinished bool
	IsActive     bool
	Ingredients  []RecipeIngredient
}

// RecipeIngredient - модель ингредиента рецепта
type RecipeIngredient struct {
	ID                string
	RecipeID          string
	NomenclatureID    *string
	IngredientRecipeID *string
	NetQuantity      float64
	GrossQuantity    float64
	Unit             string
	IsOptional       bool
}

