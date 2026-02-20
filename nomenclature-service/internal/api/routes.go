package api

import (
	"github.com/gin-gonic/gin"
	"zephyrvpn/nomenclature-service/internal/middleware"
	"zephyrvpn/nomenclature-service/internal/services"
)

// RegisterRoutes регистрирует все HTTP роуты для nomenclature-service
func RegisterRoutes(r *gin.Engine, controller *NomenclatureController, authService *services.AuthService) {
	// Middleware для проверки авторизации
	if authService != nil {
		r.Use(middleware.AuthMiddleware(authService))
	}
	// API v1 (legacy - для обратной совместимости)
	apiGroup := r.Group("/api/v1/inventory/nomenclature")
	{
		// CRUD товаров
		apiGroup.GET("", controller.GetNomenclatureItems)
		apiGroup.GET("/:id", controller.GetNomenclatureItem)
		apiGroup.POST("", controller.CreateNomenclatureItem)
		apiGroup.PUT("/:id", controller.UpdateNomenclatureItem)
		apiGroup.DELETE("/:id", controller.DeleteNomenclatureItem)

		// Категории
		apiGroup.GET("/categories", controller.GetNomenclatureCategories)
		apiGroup.POST("/categories", controller.CreateNomenclatureCategory)
		apiGroup.PUT("/categories/:id", controller.UpdateNomenclatureCategory)
		apiGroup.DELETE("/categories/:id", controller.DeleteNomenclatureCategory)
	}

	// API v1 - разделение по типам товаров (best practice)
	v1Group := r.Group("/v1/nomenclature")
	{
		// Ингредиенты (для закупщика) - требуют staff_role = "procurement"
		ingredientsGroup := v1Group.Group("/ingredients")
		{
			ingredientsGroup.POST("", middleware.RequireStaffRole("procurement"), controller.CreateIngredient)      // Создать ингредиент
			ingredientsGroup.PATCH("/:id", middleware.RequireStaffRole("procurement"), controller.UpdateIngredient) // Обновить ингредиент (только cost_price)
			ingredientsGroup.GET("/:id", controller.GetIngredient)      // Получить ингредиент (публичный)
			ingredientsGroup.GET("", controller.GetIngredients)          // Список ингредиентов (публичный)
		}

		// Блюда (для маркетолога) - требуют staff_role = "marketing" или "admin"
		dishesGroup := v1Group.Group("/dishes")
		{
			dishesGroup.POST("", middleware.RequireStaffRole("marketing", "admin"), controller.CreateDish)      // Создать блюдо
			dishesGroup.PATCH("/:id", middleware.RequireStaffRole("marketing", "admin"), controller.UpdateDish) // Обновить блюдо (только sales_price, image_url, description)
			dishesGroup.GET("/:id", controller.GetDish)       // Получить блюдо (публичный)
			dishesGroup.GET("", controller.GetDishes)        // Список блюд (публичный)
		}

		// Общие эндпоинты (для всех сервисов)
		v1Group.GET("/:id", controller.GetNomenclatureItem) // Получить товар по ID (любой тип, публичный)
	}

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"service": "nomenclature-service",
			"version": "1.0.0",
		})
	})
}

