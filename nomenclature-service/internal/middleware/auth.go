package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"zephyrvpn/nomenclature-service/internal/services"
)

// AuthMiddleware проверяет токен через auth-service и устанавливает user context
func AuthMiddleware(authService *services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Публичные пути (не требуют авторизации)
		path := c.Request.URL.Path
		
		// GET запросы для чтения - публичные (best practice: read-heavy, write-protected)
		if c.Request.Method == "GET" {
			// Health check всегда публичный
			if path == "/health" {
				c.Next()
				return
			}
			// Все GET запросы на /api/v1/inventory/nomenclature - публичные (legacy API)
			if strings.HasPrefix(path, "/api/v1/inventory/nomenclature") {
				c.Next()
				return
			}
			// Все GET запросы на /v1/nomenclature - публичные (новый API)
			if strings.HasPrefix(path, "/v1/nomenclature") {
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

		// Проверяем токен через auth-service (бизнес-логика в сервисе)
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

// RequireRole проверяет, что пользователь имеет одну из указанных ролей
func RequireRole(allowedRoles ...string) gin.HandlerFunc {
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

		// Проверяем, есть ли роль в списке разрешенных
		for _, allowedRole := range allowedRoles {
			if roleStr == allowedRole {
				c.Next()
				return
			}
		}

		// Проверяем SuperAdmin (имеет доступ ко всему)
		isSuperAdmin, exists := c.Get("is_super_admin")
		if exists && isSuperAdmin.(bool) {
			c.Next()
			return
		}

		c.JSON(http.StatusForbidden, gin.H{
			"error":         "Insufficient permissions",
			"required_roles": allowedRoles,
			"user_role":     roleStr,
		})
		c.Abort()
	}
}

// RequireStaffRole проверяет, что пользователь имеет одну из указанных staff ролей
// Используется для разделения прав: закупщик (procurement) vs маркетолог (marketing)
func RequireStaffRole(allowedStaffRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		staffRole, exists := c.Get("staff_role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Staff role not found in context",
			})
			c.Abort()
			return
		}

		staffRoleStr := staffRole.(string)

		// Проверяем, есть ли staff роль в списке разрешенных
		for _, allowedStaffRole := range allowedStaffRoles {
			if staffRoleStr == allowedStaffRole {
				c.Next()
				return
			}
		}

		// Проверяем SuperAdmin (имеет доступ ко всему)
		isSuperAdmin, exists := c.Get("is_super_admin")
		if exists && isSuperAdmin.(bool) {
			c.Next()
			return
		}

		c.JSON(http.StatusForbidden, gin.H{
			"error":              "Insufficient permissions",
			"required_staff_roles": allowedStaffRoles,
			"user_staff_role":    staffRoleStr,
		})
		c.Abort()
	}
}

