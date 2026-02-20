package api

import (
	"github.com/gin-gonic/gin"
	"zephyrvpn/menu-service/internal/services"
)

// RegisterRoutes регистрирует все HTTP роуты для menu-service
func RegisterRoutes(r *gin.Engine, menuService *services.MenuService) {
	handler := NewMenuHandler(menuService)

	// API v1
	v1 := r.Group("/v1")
	{
		v1.GET("/menu", handler.GetMenu)
		v1.GET("/pizzas", handler.GetPizzas)
		v1.GET("/extras", handler.GetExtras)
		v1.GET("/sets", handler.GetSets)
		
		// Админские эндпоинты
		v1.POST("/cache/invalidate", handler.InvalidateCache)
		v1.POST("/cache/reload", handler.ForceReload) // Принудительная перезагрузка из БД
	}

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"service": "menu-service",
			"version": "1.0.0",
		})
	})
}

