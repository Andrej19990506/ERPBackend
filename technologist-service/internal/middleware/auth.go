package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"zephyrvpn/technologist-service/internal/services"
)

// AuthMiddleware проверяет токен через auth-service и устанавливает user context
func AuthMiddleware(authService *services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Публичные пути (не требуют авторизации)
		publicPaths := []string{"/health", "/api/v1/health"}
		path := c.Request.URL.Path
		
		for _, publicPath := range publicPaths {
			if path == publicPath {
				c.Next()
				return
			}
		}

		// Получаем токен из заголовка Authorization
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Authorization header is required",
			})
			c.Abort()
			return
		}

		// Проверяем формат "Bearer <token>"
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid authorization header format. Expected: Bearer <token>",
			})
			c.Abort()
			return
		}

		tokenString := parts[1]

		// Проверяем токен через auth-service
		userInfo, err := authService.GetUserInfo(context.Background(), tokenString)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": err.Error(),
			})
			c.Abort()
			return
		}

		// Сохраняем user info в context для использования в handlers
		c.Set("user_info", userInfo)
		c.Set("user_id", userInfo.UserID)
		c.Set("user_role", userInfo.Role)
		c.Set("staff_role", userInfo.StaffRole)
		c.Set("is_super_admin", userInfo.IsSuperAdmin)

		c.Next()
	}
}

// RequireTechnologistRole проверяет, что пользователь имеет роль Technologist или SuperAdmin
func RequireTechnologistRole() gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "User role not found in context",
			})
			c.Abort()
			return
		}

		roleStr := userRole.(string)

		// Проверяем SuperAdmin (имеет доступ ко всему)
		isSuperAdmin, exists := c.Get("is_super_admin")
		if exists && isSuperAdmin.(bool) {
			c.Next()
			return
		}

		// Проверяем роль Technologist
		if roleStr == "Technologist" {
			c.Next()
			return
		}

		c.JSON(http.StatusForbidden, gin.H{
			"error": "Insufficient permissions. Required role: Technologist or SuperAdmin",
			"user_role": roleStr,
		})
		c.Abort()
	}
}

