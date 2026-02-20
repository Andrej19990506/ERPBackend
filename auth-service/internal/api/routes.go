package api

import (
	"github.com/gin-gonic/gin"
	"zephyrvpn/auth-service/internal/config"
	"zephyrvpn/auth-service/internal/services"
)

// RegisterRoutes регистрирует все роуты
func RegisterRoutes(r *gin.Engine, service *services.AuthService, cfg *config.Config) {
	handler := NewAuthHandler(service, cfg)

	apiGroup := r.Group("/api/v1")
	authGroup := apiGroup.Group("/auth")
	{
		authGroup.POST("/login", handler.Login)
		authGroup.POST("/super-admin/login", handler.SuperAdminLogin)
		authGroup.POST("/refresh", handler.RefreshToken)
		authGroup.POST("/logout", handler.Logout)
		authGroup.GET("/me", handler.Me)
	}
}
