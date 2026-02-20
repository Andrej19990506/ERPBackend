package api

import (
	"github.com/gin-gonic/gin"
)

// RegisterRoutes регистрирует все HTTP роуты для procurement-service
func RegisterRoutes(r *gin.Engine, catalogController *ProcurementCatalogController) {
	// API v1
	v1 := r.Group("/api/v1/procurement")
	{
		// Каталог поставщиков
		v1.GET("/setup-template", catalogController.GetSetupTemplate)
		v1.POST("/save-catalog", catalogController.SaveCatalog)
		v1.GET("/catalog-item-price", catalogController.GetCatalogItemPrice)

		// Правила конвертации единиц измерения
		v1.GET("/uom-rules", catalogController.GetUoMConversionRules)
		v1.POST("/uom-rules", catalogController.CreateUoMConversionRule)
		v1.PUT("/uom-rules/:id", catalogController.UpdateUoMConversionRule)
		v1.DELETE("/uom-rules/:id", catalogController.DeleteUoMConversionRule)
		v1.POST("/calculate-multiplier", catalogController.CalculateMultiplier)
	}

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"service": "procurement-service",
			"version": "1.0.0",
		})
	})
}

