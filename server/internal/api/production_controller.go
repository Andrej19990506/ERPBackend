package api

import (
	"log"
	"net/http"
	"zephyrvpn/server/internal/services"

	"github.com/gin-gonic/gin"
)

// ProductionController обрабатывает запросы для управления производством
type ProductionController struct {
	explosionService *services.RecipeExplosionService
}

// NewProductionController создает новый контроллер
func NewProductionController(explosionService *services.RecipeExplosionService) *ProductionController {
	return &ProductionController{
		explosionService: explosionService,
	}
}

// ExplodeRecipeRequest запрос на расчет ингредиентов
type ExplodeRecipeRequest struct {
	RecipeID           string  `json:"recipe_id" binding:"required"`
	ProductionQuantity float64 `json:"production_quantity" binding:"required,gt=0"`
}

// CreateProductionActRequest запрос на создание акта производства
type CreateProductionActRequest struct {
	RecipeID       string  `json:"recipe_id" binding:"required"`
	OutputItemID   string  `json:"output_item_id" binding:"required"`
	OutputQuantity float64 `json:"output_quantity" binding:"required,gt=0"`
	BranchID       string  `json:"branch_id" binding:"required"`
	PerformedBy    string  `json:"performed_by"`
}

// ConfirmProductionActRequest запрос на подтверждение акта
type ConfirmProductionActRequest struct {
	ActID string `json:"act_id" binding:"required"`
}

// ExplodeRecipe выполняет рекурсивный расчет ингредиентов
// @Summary Рассчитать ингредиенты для рецепта
// @Description Выполняет "взрыв" рецепта - рекурсивный расчет всех ингредиентов с учетом вложенности
// @Tags Production
// @Accept json
// @Produce json
// @Param request body ExplodeRecipeRequest true "Параметры расчета"
// @Success 200 {object} services.ExplosionResult
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /api/production/explode-recipe [post]
func (pc *ProductionController) ExplodeRecipe(c *gin.Context) {
	var req ExplodeRecipeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("❌ Ошибка валидации: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	log.Printf("🔍 API: ExplodeRecipe для recipe_id=%s, quantity=%.2f", req.RecipeID, req.ProductionQuantity)

	result, err := pc.explosionService.ExplodeRecipe(req.RecipeID, req.ProductionQuantity)
	if err != nil {
		log.Printf("❌ Ошибка расчета ингредиентов: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Не удалось выполнить расчет ингредиентов",
			"details": err.Error(),
		})
		return
	}

	// Заполняем рассчитанную стоимость по строкам (для RAW) для отображения в UI
	pc.explosionService.EnrichWithLineCosts(result)

	// Рассчитываем общую себестоимость
	totalCost, err := pc.explosionService.CalculateTotalCost(result.RawMaterials)
	if err != nil {
		log.Printf("⚠️ Ошибка расчета себестоимости: %v", err)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"raw_materials":       result.RawMaterials,
			"all_ingredients":     result.AllIngredients,
			"max_nesting_level":   result.MaxNestingLevel,
			"total_ingredients":   result.TotalIngredients,
			"total_raw_materials": result.TotalRawMaterials,
			"total_cost":          totalCost.InexactFloat64(),
			"cost_per_unit":       totalCost.InexactFloat64() / req.ProductionQuantity,
		},
	})
}

// CreateProductionAct создает акт производства
// @Summary Создать акт производства
// @Description Создает акт производства с расчетом ингредиентов и себестоимости (статус DRAFT)
// @Tags Production
// @Accept json
// @Produce json
// @Param request body CreateProductionActRequest true "Данные акта производства"
// @Success 201 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /api/production/acts [post]
func (pc *ProductionController) CreateProductionAct(c *gin.Context) {
	var req CreateProductionActRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("❌ Ошибка валидации: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	// Получаем username из контекста (если есть авторизация)
	performedBy := req.PerformedBy
	if performedBy == "" {
		if username, exists := c.Get("username"); exists {
			performedBy = username.(string)
		} else {
			performedBy = "system"
		}
	}

	log.Printf("🏭 API: Создание акта производства для recipe=%s, qty=%.2f", req.RecipeID, req.OutputQuantity)

	act, err := pc.explosionService.CreateProductionAct(
		req.RecipeID,
		req.OutputItemID,
		req.OutputQuantity,
		req.BranchID,
		performedBy,
	)
	if err != nil {
		log.Printf("❌ Ошибка создания акта производства: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Не удалось создать акт производства",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"success": true,
		"message": "Акт производства создан (требует подтверждения)",
		"data": gin.H{
			"act_id":        act.ID,
			"status":        act.Status,
			"total_cost":    act.TotalCost,
			"cost_per_unit": act.CostPerUnit,
		},
	})
}

// ConfirmProductionAct подтверждает акт производства и списывает ингредиенты
// @Summary Подтвердить акт производства
// @Description Подтверждает акт производства и выполняет списание ингредиентов со склада
// @Tags Production
// @Accept json
// @Produce json
// @Param request body ConfirmProductionActRequest true "ID акта"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /api/production/acts/confirm [post]
func (pc *ProductionController) ConfirmProductionAct(c *gin.Context) {
	var req ConfirmProductionActRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		log.Printf("❌ Ошибка валидации: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	log.Printf("✅ API: Подтверждение акта производства %s", req.ActID)

	err := pc.explosionService.ConfirmProductionAct(req.ActID)
	if err != nil {
		log.Printf("❌ Ошибка подтверждения акта: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Не удалось подтвердить акт производства",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Акт производства подтвержден, ингредиенты списаны со склада",
	})
}

// ValidateRecipe проверяет рецепт на циклические зависимости
// @Summary Проверить рецепт на циклы
// @Description Проверяет наличие циклических зависимостей в рецепте
// @Tags Production
// @Accept json
// @Produce json
// @Param recipe_id query string true "ID рецепта"
// @Success 200 {object} map[string]interface{}
// @Failure 400 {object} map[string]interface{}
// @Failure 500 {object} map[string]interface{}
// @Router /api/production/validate-recipe [get]
func (pc *ProductionController) ValidateRecipe(c *gin.Context) {
	recipeID := c.Query("recipe_id")
	if recipeID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "recipe_id обязателен",
		})
		return
	}

	log.Printf("🔍 API: Проверка рецепта %s на циклические зависимости", recipeID)

	err := pc.explosionService.ValidateRecipeCircularDependency(recipeID)
	if err != nil {
		log.Printf("❌ Обнаружена циклическая зависимость: %v", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error":   "Обнаружена циклическая зависимость",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Рецепт валиден, циклических зависимостей не обнаружено",
	})
}
