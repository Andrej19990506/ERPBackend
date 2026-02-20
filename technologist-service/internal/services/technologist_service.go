package services

import (
	"context"
	"fmt"
	"log"

	"zephyrvpn/technologist-service/internal/clients"
	"zephyrvpn/technologist-service/internal/models"
	"zephyrvpn/technologist-service/internal/repositories"

	"gorm.io/gorm"
)

// TechnologistService управляет dashboard и аналитикой для технолога
type TechnologistService struct {
	db              *gorm.DB
	recipeRepo      *repositories.RecipeRepository
	stockClient     *clients.StockClient
}

// NewTechnologistService создает новый сервис технолога
func NewTechnologistService(db *gorm.DB, stockClient *clients.StockClient) *TechnologistService {
	return &TechnologistService{
		db:          db,
		recipeRepo:  repositories.NewRecipeRepository(db),
		stockClient: stockClient,
	}
}

// ProductionDashboardData представляет данные для Production Dashboard
type ProductionDashboardData struct {
	// Статистика рецептов
	ActiveRecipesCount   int                   `json:"active_recipes_count"`
	SemiFinishedCount    int                   `json:"semi_finished_count"`
	FinishedGoodsCount   int                   `json:"finished_goods_count"`
	
	// Food Cost Variance (колебания цен на ключевые ингредиенты)
	FoodCostVariance    []FoodCostVarianceItem `json:"food_cost_variance"`
	
	// Waste & Loss Report (топ-5 товаров с наибольшими потерями за 24ч)
	WasteLossReport     []WasteLossItem        `json:"waste_loss_report"`
	
	// Recipe Integrity (рецепты с проблемами)
	RecipeIntegrity     RecipeIntegrityData    `json:"recipe_integrity"`
	
	// Critical Stock Alert (только критические товары ниже минимума)
	CriticalStockAlerts []CriticalStockAlert   `json:"critical_stock_alerts"`
	
	// Action Required (товары, требующие внимания)
	ActionRequired     []ActionRequiredItem   `json:"action_required"`
}

type FoodCostVarianceItem struct {
	NomenclatureID   string  `json:"nomenclature_id"`
	Name             string  `json:"name"`
	CurrentPrice     float64 `json:"current_price"`
	PreviousPrice    float64 `json:"previous_price"`
	PriceChange      float64 `json:"price_change"`
	PriceChangePercent float64 `json:"price_change_percent"`
	Unit             string  `json:"unit"`
	IsKeyIngredient  bool    `json:"is_key_ingredient"`
}

type WasteLossItem struct {
	NomenclatureID   string  `json:"nomenclature_id"`
	Name             string  `json:"name"`
	WasteQuantity    float64 `json:"waste_quantity"`
	Unit             string  `json:"unit"`
	WasteValue       float64 `json:"waste_value"`
	MovementCount    int     `json:"movement_count"`
}

type RecipeIntegrityData struct {
	TotalDishes     int                  `json:"total_dishes"`
	ExistingRecipes int                  `json:"existing_recipes"`
	ValidRecipes    int                  `json:"valid_recipes"`
	InvalidRecipes  []RecipeIntegrityIssue `json:"invalid_recipes"`
	IsComplete      bool                 `json:"is_complete"`
}

type RecipeIntegrityIssue struct {
	RecipeID          string   `json:"recipe_id"`
	RecipeName        string   `json:"recipe_name"`
	Issues            []string `json:"issues"`
	AffectedIngredients []string `json:"affected_ingredients"`
}

type CriticalStockAlert struct {
	NomenclatureID   string  `json:"nomenclature_id"`
	Name             string  `json:"name"`
	CurrentStock     float64 `json:"current_stock"`
	MinStockLevel    float64 `json:"min_stock_level"`
	ShortageQty      float64 `json:"shortage_qty"`
	Unit             string  `json:"unit"`
	AffectedRecipes  []string `json:"affected_recipes"`
}

type ActionRequiredItem struct {
	NomenclatureID   string   `json:"nomenclature_id"`
	Name             string   `json:"name"`
	SKU              string   `json:"sku"`
	CategoryName     string   `json:"category_name"`
	Issue            string   `json:"issue"`
	IssueDescription string   `json:"issue_description"`
	RecipeID         *string  `json:"recipe_id,omitempty"`
	RecipeName       *string  `json:"recipe_name,omitempty"`
}

// GetProductionDashboard возвращает данные для Production Dashboard
func (ts *TechnologistService) GetProductionDashboard(branchID string) (*ProductionDashboardData, error) {
	dashboard := &ProductionDashboardData{}

	// 1. Подсчитываем рецепты
	var activeRecipesCount, semiFinishedCount, finishedGoodsCount int64
	ts.db.Model(&models.Recipe{}).
		Where("is_active = true AND deleted_at IS NULL").
		Count(&activeRecipesCount)
	
	ts.db.Model(&models.Recipe{}).
		Where("is_active = true AND is_semi_finished = true AND deleted_at IS NULL").
		Count(&semiFinishedCount)
	
	ts.db.Model(&models.Recipe{}).
		Where("is_active = true AND is_semi_finished = false AND deleted_at IS NULL").
		Count(&finishedGoodsCount)

	dashboard.ActiveRecipesCount = int(activeRecipesCount)
	dashboard.SemiFinishedCount = int(semiFinishedCount)
	dashboard.FinishedGoodsCount = int(finishedGoodsCount)

	// 2. Food Cost Variance (через StockService gRPC)
	foodCostVariance, err := ts.getFoodCostVariance(branchID)
	if err != nil {
		log.Printf("⚠️ Ошибка получения Food Cost Variance: %v", err)
		dashboard.FoodCostVariance = []FoodCostVarianceItem{}
	} else {
		dashboard.FoodCostVariance = foodCostVariance
	}

	// 3. Waste & Loss Report (через StockService gRPC)
	wasteLoss, err := ts.getWasteLossReport(branchID)
	if err != nil {
		log.Printf("⚠️ Ошибка получения Waste & Loss Report: %v", err)
		dashboard.WasteLossReport = []WasteLossItem{}
	} else {
		dashboard.WasteLossReport = wasteLoss
	}

	// 4. Recipe Integrity (проверка рецептов на проблемы)
	recipeIntegrity, err := ts.getRecipeIntegrity(branchID)
	if err != nil {
		log.Printf("⚠️ Ошибка получения Recipe Integrity: %v", err)
		dashboard.RecipeIntegrity = RecipeIntegrityData{}
	} else {
		dashboard.RecipeIntegrity = recipeIntegrity
	}

	// 5. Critical Stock Alert (через StockService gRPC)
	criticalStock, err := ts.getCriticalStockAlerts(branchID)
	if err != nil {
		log.Printf("⚠️ Ошибка получения Critical Stock Alerts: %v", err)
		dashboard.CriticalStockAlerts = []CriticalStockAlert{}
	} else {
		dashboard.CriticalStockAlerts = criticalStock
	}

	// 6. Action Required (товары, требующие внимания)
	actionRequired, err := ts.getActionRequired()
	if err != nil {
		log.Printf("⚠️ Ошибка получения Action Required: %v", err)
		dashboard.ActionRequired = []ActionRequiredItem{}
	} else {
		dashboard.ActionRequired = actionRequired
	}

	return dashboard, nil
}

// getFoodCostVariance получает колебания цен через StockService gRPC
func (ts *TechnologistService) getFoodCostVariance(branchID string) ([]FoodCostVarianceItem, error) {
	// Находим ключевые ингредиенты (используются в >3 рецептах)
	var keyIngredients []struct {
		NomenclatureID string
		RecipeCount    int64
	}
	
	if err := ts.db.Model(&models.RecipeIngredient{}).
		Select("nomenclature_id, COUNT(DISTINCT recipe_id) as recipe_count").
		Where("nomenclature_id IS NOT NULL").
		Group("nomenclature_id").
		Having("COUNT(DISTINCT recipe_id) > 3").
		Scan(&keyIngredients).Error; err != nil {
		return nil, fmt.Errorf("ошибка поиска ключевых ингредиентов: %w", err)
	}

	// Собираем список ID для запроса к StockService
	nomenclatureIDs := make([]string, 0, len(keyIngredients))
	for _, ing := range keyIngredients {
		nomenclatureIDs = append(nomenclatureIDs, ing.NomenclatureID)
	}

	// Запрашиваем через gRPC клиент (пока моки)
	ctx := context.Background()
	varianceData, err := ts.stockClient.GetFoodCostVariance(ctx, branchID, nomenclatureIDs)
	if err != nil {
		return nil, err
	}

	// Конвертируем в формат dashboard
	result := make([]FoodCostVarianceItem, len(varianceData))
	for i, v := range varianceData {
		result[i] = FoodCostVarianceItem{
			NomenclatureID:    v.NomenclatureID,
			Name:              v.Name,
			CurrentPrice:      v.CurrentPrice,
			PreviousPrice:     v.PreviousPrice,
			PriceChange:       v.PriceChange,
			PriceChangePercent: v.PriceChangePercent,
			Unit:              v.Unit,
			IsKeyIngredient:   v.IsKeyIngredient,
		}
	}

	return result, nil
}

// getWasteLossReport получает отчет о потерях через StockService gRPC
func (ts *TechnologistService) getWasteLossReport(branchID string) ([]WasteLossItem, error) {
	ctx := context.Background()
	wasteData, err := ts.stockClient.GetWasteLossReport(ctx, branchID, 24) // последние 24 часа
	if err != nil {
		return nil, err
	}

	result := make([]WasteLossItem, len(wasteData))
	for i, w := range wasteData {
		result[i] = WasteLossItem{
			NomenclatureID: w.NomenclatureID,
			Name:           w.Name,
			WasteQuantity:  w.WasteQuantity,
			Unit:           w.Unit,
			WasteValue:     w.WasteValue,
			MovementCount:  w.MovementCount,
		}
	}

	return result, nil
}

// getCriticalStockAlerts получает критические остатки через StockService gRPC
func (ts *TechnologistService) getCriticalStockAlerts(branchID string) ([]CriticalStockAlert, error) {
	// Получаем список рецептов, которые используют ингредиенты
	var recipeIDs []string
	if err := ts.db.Model(&models.Recipe{}).
		Where("is_active = true AND deleted_at IS NULL").
		Pluck("id", &recipeIDs).Error; err != nil {
		return nil, fmt.Errorf("ошибка получения рецептов: %w", err)
	}

	ctx := context.Background()
	alerts, err := ts.stockClient.GetCriticalStockAlerts(ctx, branchID, recipeIDs)
	if err != nil {
		return nil, err
	}

	result := make([]CriticalStockAlert, len(alerts))
	for i, a := range alerts {
		result[i] = CriticalStockAlert{
			NomenclatureID:  a.NomenclatureID,
			Name:           a.Name,
			CurrentStock:   a.CurrentStock,
			MinStockLevel:  a.MinStockLevel,
			ShortageQty:    a.ShortageQty,
			Unit:           a.Unit,
			AffectedRecipes: a.AffectedRecipes,
		}
	}

	return result, nil
}

// getRecipeIntegrity проверяет рецепты на проблемы с ингредиентами
func (ts *TechnologistService) getRecipeIntegrity(branchID string) (RecipeIntegrityData, error) {
	var data RecipeIntegrityData

	// 1. Считаем существующие рецепты (готовые блюда, не полуфабрикаты)
	var existingRecipesCount int64
	if err := ts.db.Model(&models.Recipe{}).
		Where("is_active = true AND is_semi_finished = false AND deleted_at IS NULL").
		Count(&existingRecipesCount).Error; err != nil {
		return data, fmt.Errorf("ошибка подсчета рецептов: %w", err)
	}
	data.ExistingRecipes = int(existingRecipesCount)

	// 2. Загружаем все активные рецепты с ингредиентами для проверки валидности
	var recipes []models.Recipe
	if err := ts.db.Where("is_active = true AND deleted_at IS NULL").
		Preload("Ingredients").
		Find(&recipes).Error; err != nil {
		return data, fmt.Errorf("ошибка загрузки рецептов: %w", err)
	}

	data.ValidRecipes = 0

	for _, recipe := range recipes {
		var issues []string
		var affectedIngredients []string
		isValid := true

		for _, ing := range recipe.Ingredients {
			// Проверка: Если ингредиент - полуфабрикат, проверяем его существование
			if ing.IngredientRecipeID != nil {
				var subRecipe models.Recipe
				if err := ts.db.First(&subRecipe, "id = ?", *ing.IngredientRecipeID).Error; err != nil {
					issues = append(issues, fmt.Sprintf("Полуфабрикат не найден (ID: %s)", *ing.IngredientRecipeID))
					affectedIngredients = append(affectedIngredients, *ing.IngredientRecipeID)
					isValid = false
				} else if !subRecipe.IsActive {
					issues = append(issues, fmt.Sprintf("Полуфабрикат '%s' неактивен", subRecipe.Name))
					affectedIngredients = append(affectedIngredients, subRecipe.Name)
					isValid = false
				}
			}

			// Проверка номенклатуры - через gRPC (пока пропускаем, т.к. нет nomenclature-service)
			// TODO: валидация через gRPC клиент nomenclature-service
		}

		if isValid && len(recipe.Ingredients) > 0 {
			data.ValidRecipes++
		} else if len(issues) > 0 {
			data.InvalidRecipes = append(data.InvalidRecipes, RecipeIntegrityIssue{
				RecipeID:            recipe.ID,
				RecipeName:          recipe.Name,
				Issues:              issues,
				AffectedIngredients: affectedIngredients,
			})
		}
	}

	// TotalDishes - будет через gRPC nomenclature-service (пока 0)
	data.TotalDishes = 0
	data.IsComplete = false

	return data, nil
}

// getActionRequired находит товары, требующие внимания
func (ts *TechnologistService) getActionRequired() ([]ActionRequiredItem, error) {
	var items []ActionRequiredItem

	// Находим рецепты без ингредиентов
	var recipesWithoutIngredients []models.Recipe
	if err := ts.db.Where("is_active = true AND deleted_at IS NULL").
		Preload("Ingredients").
		Find(&recipesWithoutIngredients).Error; err != nil {
		return nil, fmt.Errorf("ошибка загрузки рецептов: %w", err)
	}

	for _, recipe := range recipesWithoutIngredients {
		if len(recipe.Ingredients) == 0 {
			items = append(items, ActionRequiredItem{
				Name:             recipe.Name,
				Issue:            "missing_ingredients",
				IssueDescription: "Технологическая карта пуста (нет ингредиентов)",
				RecipeID:         &recipe.ID,
				RecipeName:       &recipe.Name,
			})
		}
	}

	// TODO: Товары без рецептов - через gRPC nomenclature-service
	// Пока не можем проверить, т.к. нет доступа к NomenclatureItem

	return items, nil
}

