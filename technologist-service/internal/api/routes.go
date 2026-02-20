package api

import (
	"zephyrvpn/technologist-service/internal/middleware"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes регистрирует все API routes
func RegisterRoutes(r *gin.Engine, handler *Handler) {
	// API v1 (требует аутентификации и роли технолога)
	v1 := r.Group("/api/v1")
	v1.Use(middleware.RequireTechnologistRole()) // Проверка роли технолога или SuperAdmin
	{
		// Technologist Dashboard
		v1.GET("/technologist/dashboard", handler.GetProductionDashboard)

		// Recipes
		recipes := v1.Group("/recipes")
		{
			recipes.GET("", handler.GetRecipes)                    // Список всех рецептов (должен быть ПЕРЕД /:id)
			recipes.POST("", handler.CreateRecipe)                  // Создать рецепт
			recipes.GET("/:id/versions", handler.GetRecipeVersions) // Версии рецепта (должен быть ПЕРЕД /:id)
			recipes.POST("/:id/versions/:version/restore", handler.RestoreRecipeVersion) // Откатить к версии
			recipes.GET("/:id/usage-tree", handler.GetRecipeUsageTree) // Дерево использования
			recipes.GET("/:id", handler.GetRecipe)                  // Получить рецепт (в конце)
			recipes.PUT("/:id", handler.UpdateRecipe)                // Обновить рецепт
			recipes.DELETE("/:id", handler.DeleteRecipe)            // Удалить рецепт
		}

		// Recipe Nodes (folders)
		nodes := v1.Group("/recipe-nodes")
		{
			nodes.GET("", handler.GetFolderContent)    // Содержимое папки
			nodes.POST("", handler.CreateRecipeNode)    // Создать узел
			nodes.PUT("/:id", handler.UpdateRecipeNode) // Обновить узел
			nodes.DELETE("/:id", handler.DeleteRecipeNode) // Удалить узел
		}
	}
}

