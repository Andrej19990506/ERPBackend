package api

import (
	"github.com/gin-gonic/gin"
)

// SetupRoutes регистрирует все маршруты для organization-service
func SetupRoutes(router *gin.Engine, legalEntityController *LegalEntityController, branchController *BranchController) {
	apiGroup := router.Group("/api/v1")
	{
		// LegalEntity routes
		apiGroup.GET("/legal-entities", legalEntityController.GetLegalEntities)
		apiGroup.GET("/legal-entities/:id", legalEntityController.GetLegalEntity)
		apiGroup.POST("/legal-entities", legalEntityController.CreateLegalEntity)
		apiGroup.PUT("/legal-entities/:id", legalEntityController.UpdateLegalEntity)
		apiGroup.DELETE("/legal-entities/:id", legalEntityController.DeleteLegalEntity)

		// Branch routes
		apiGroup.GET("/branches", branchController.GetBranches)
		apiGroup.GET("/branches/:id", branchController.GetBranch)
		apiGroup.POST("/branches", branchController.CreateBranch)
		apiGroup.PUT("/branches/:id", branchController.UpdateBranch)
		apiGroup.DELETE("/branches/:id", branchController.DeleteBranch)
	}

	// Health check
	router.GET("/health", branchController.HealthCheck)
}

