package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"zephyrvpn/server/internal/models"
)

// JWTClaims представляет claims в JWT токене
type JWTClaims struct {
	UserID        string `json:"user_id"`
	Username      string `json:"username,omitempty"`
	Email         string `json:"email,omitempty"`
	Phone         string `json:"phone,omitempty"`
	Role          string `json:"role"`
	StaffRole     string `json:"staff_role,omitempty"` // Должность сотрудника (Cook, Courier, etc.)
	LegalEntityID string `json:"legal_entity_id,omitempty"`
	IsSuperAdmin  bool   `json:"is_super_admin,omitempty"`
	jwt.RegisteredClaims
}

// AuthMiddleware проверяет JWT токен и устанавливает user context
func AuthMiddleware(jwtSecret string, db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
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

		// Парсим и проверяем токен
		claims := &JWTClaims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			// Проверяем алгоритм подписи
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(jwtSecret), nil
		})

		if err != nil || !token.Valid {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid or expired token",
			})
			c.Abort()
			return
		}

		// Проверяем срок действия токена
		if claims.ExpiresAt != nil && claims.ExpiresAt.Time.Before(time.Now()) {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Token expired",
			})
			c.Abort()
			return
		}

		// Если это SuperAdmin, проверяем активность в БД
		if claims.IsSuperAdmin && db != nil {
			var superAdmin models.SuperAdmin
			if err := db.Where("id = ? AND is_active = ?", claims.UserID, true).First(&superAdmin).Error; err != nil {
				c.JSON(http.StatusUnauthorized, gin.H{
					"error": "SuperAdmin account is inactive or not found",
				})
				c.Abort()
				return
			}
		}

		// Если это обычный User, проверяем активность в БД
		if !claims.IsSuperAdmin && db != nil {
			var user models.User
			if err := db.Where("id = ?", claims.UserID).First(&user).Error; err != nil {
				c.JSON(http.StatusUnauthorized, gin.H{
					"error": "User not found",
				})
				c.Abort()
				return
			}

			// Проверяем статус пользователя
			if user.Status != models.UserStatusActive {
				c.JSON(http.StatusForbidden, gin.H{
					"error": "User account is not active",
				})
				c.Abort()
				return
			}

			// Обновляем claims из БД (на случай изменения роли)
			claims.Role = string(user.Role)
		}

		// Сохраняем claims в context для использования в handlers
		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("email", claims.Email)
		c.Set("phone", claims.Phone)
		c.Set("role", claims.Role)
		c.Set("staff_role", claims.StaffRole)
		c.Set("legal_entity_id", claims.LegalEntityID)
		c.Set("is_super_admin", claims.IsSuperAdmin)
		c.Set("claims", claims)

		c.Next()
	}
}

// RequireRole проверяет, что пользователь имеет одну из указанных ролей
func RequireRole(allowedRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole, exists := c.Get("role")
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
			"error":          "Insufficient permissions",
			"required_roles": allowedRoles,
			"user_role":      roleStr,
		})
		c.Abort()
	}
}

// RequireStaffRole проверяет, что пользователь имеет одну из указанных должностей (Staff.RoleName)
func RequireStaffRole(allowedStaffRoles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		staffRole, exists := c.Get("staff_role")
		if !exists || staffRole == nil {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "Staff role not found. This endpoint requires staff authentication",
			})
			c.Abort()
			return
		}

		staffRoleStr := staffRole.(string)

		// Проверяем, есть ли должность в списке разрешенных
		for _, allowedRole := range allowedStaffRoles {
			if staffRoleStr == allowedRole {
				c.Next()
				return
			}
		}

		// SuperAdmin имеет доступ ко всему
		isSuperAdmin, exists := c.Get("is_super_admin")
		if exists && isSuperAdmin.(bool) {
			c.Next()
			return
		}

		c.JSON(http.StatusForbidden, gin.H{
			"error":                "Insufficient staff permissions",
			"required_staff_roles": allowedStaffRoles,
			"user_staff_role":      staffRoleStr,
		})
		c.Abort()
	}
}

// RequireAny проверяет, что пользователь имеет хотя бы одну из указанных ролей или должностей
func RequireAny(userRoles []string, staffRoles []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Проверяем SuperAdmin (имеет доступ ко всему)
		isSuperAdmin, exists := c.Get("is_super_admin")
		if exists && isSuperAdmin.(bool) {
			c.Next()
			return
		}

		// Проверяем User.Role
		userRole, exists := c.Get("role")
		if exists {
			roleStr := userRole.(string)
			for _, allowedRole := range userRoles {
				if roleStr == allowedRole {
					c.Next()
					return
				}
			}
		}

		// Проверяем Staff.RoleName
		staffRole, exists := c.Get("staff_role")
		if exists && staffRole != nil {
			staffRoleStr := staffRole.(string)
			for _, allowedRole := range staffRoles {
				if staffRoleStr == allowedRole {
					c.Next()
					return
				}
			}
		}

		c.JSON(http.StatusForbidden, gin.H{
			"error":                "Insufficient permissions",
			"required_user_roles":  userRoles,
			"required_staff_roles": staffRoles,
		})
		c.Abort()
	}
}

// OptionalAuth - опциональная авторизация (не блокирует запрос, но устанавливает context если токен валидный)
func OptionalAuth(jwtSecret string, db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.Next()
			return
		}

		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.Next()
			return
		}

		tokenString := parts[1]
		claims := &JWTClaims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(jwtSecret), nil
		})

		if err == nil && token.Valid {
			if claims.ExpiresAt == nil || claims.ExpiresAt.Time.After(time.Now()) {
				c.Set("user_id", claims.UserID)
				c.Set("role", claims.Role)
				c.Set("staff_role", claims.StaffRole)
				c.Set("is_super_admin", claims.IsSuperAdmin)
				c.Set("claims", claims)
			}
		}

		c.Next()
	}
}
