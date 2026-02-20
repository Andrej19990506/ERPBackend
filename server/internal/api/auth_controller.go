package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"zephyrvpn/server/internal/config"
	"zephyrvpn/server/internal/middleware"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/utils"
)

// AuthController управляет API endpoints для авторизации
type AuthController struct {
	db        *gorm.DB
	jwtSecret string
}

// NewAuthController создает новый контроллер авторизации
func NewAuthController(db *gorm.DB, cfg *config.Config) *AuthController {
	jwtSecret := cfg.JWTSecret
	if jwtSecret == "" {
		jwtSecret = "your-secret-key-change-in-production"
	}
	return &AuthController{
		db:        db,
		jwtSecret: jwtSecret,
	}
}

// LoginRequest представляет запрос на вход пользователя
type LoginRequest struct {
	Phone    string `json:"phone" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse представляет ответ на вход
type LoginResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	UserID       string `json:"user_id"`
	Username     string `json:"username,omitempty"`
	Email        string `json:"email,omitempty"`
	Phone        string `json:"phone"`
	Role         string `json:"role"`
	StaffRole    string `json:"staff_role,omitempty"`
	ExpiresAt    int64  `json:"expires_at"`
}

// SuperAdminLoginRequest представляет запрос на вход супер-админа
type SuperAdminLoginRequest struct {
	Username      string `json:"username" binding:"required"`
	Password      string `json:"password" binding:"required"`
	LegalEntityID string `json:"legal_entity_id" binding:"required"`
}

// SuperAdminLoginResponse представляет ответ на вход супер-админа
type SuperAdminLoginResponse struct {
	Token         string `json:"token"`
	RefreshToken  string `json:"refresh_token,omitempty"`
	UserID        string `json:"user_id"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	ExpiresAt     int64  `json:"expires_at"`
	LegalEntityID string `json:"legal_entity_id"`
}

// RefreshTokenRequest представляет запрос на обновление токена
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// Login обрабатывает вход пользователя (User)
// POST /api/v1/auth/login
func (ac *AuthController) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	// Ищем пользователя по телефону
	var user models.User
	if err := ac.db.Where("phone = ?", req.Phone).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Неверный телефон или пароль",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка проверки учетных данных",
		})
		return
	}

	// Проверяем статус пользователя
	if user.Status != models.UserStatusActive {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Аккаунт неактивен или заблокирован",
		})
		return
	}

	// Проверяем пароль
	if user.PasswordHash == nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Пароль не установлен. Обратитесь к администратору",
		})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Неверный телефон или пароль",
		})
		return
	}

	// Загружаем Staff профиль если есть
	var staffRole string
	if user.Role == models.RoleKitchenStaff || user.Role == models.RoleCourier || user.Role == models.RoleTechnologist || user.Role == models.RoleAdmin {
		var staff models.Staff
		if err := ac.db.Where("user_id = ?", user.ID).First(&staff).Error; err == nil {
			staffRole = staff.RoleName
		}
	}

	// Генерируем JWT токен
	expiresIn := 24 * time.Hour
	claims := &middleware.JWTClaims{
		UserID:       user.ID,
		Username:     "",
		Email:        "",
		Phone:        user.Phone,
		Role:         string(user.Role),
		StaffRole:    staffRole,
		IsSuperAdmin: false,
	}

	if user.Name != nil {
		claims.Username = *user.Name
	}
	if user.Email != nil {
		claims.Email = *user.Email
	}

	token, err := utils.GenerateJWT(ac.jwtSecret, claims, expiresIn)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка генерации токена",
		})
		return
	}

	// Генерируем refresh token
	refreshToken, err := utils.GenerateRefreshToken(ac.jwtSecret, user.ID, 7*24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка генерации refresh token",
		})
		return
	}

	response := LoginResponse{
		Token:        token,
		RefreshToken: refreshToken,
		UserID:       user.ID,
		Phone:        user.Phone,
		Role:         string(user.Role),
		StaffRole:    staffRole,
		ExpiresAt:    time.Now().Add(expiresIn).Unix(),
	}

	if user.Name != nil {
		response.Username = *user.Name
	}
	if user.Email != nil {
		response.Email = *user.Email
	}

	c.JSON(http.StatusOK, response)
}

// SuperAdminLogin обрабатывает вход супер-админа
// POST /api/v1/auth/super-admin/login
func (ac *AuthController) SuperAdminLogin(c *gin.Context) {
	var req SuperAdminLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	// Ищем супер-админа по username
	var admin models.SuperAdmin
	if err := ac.db.Where("username = ? AND is_active = ?", req.Username, true).First(&admin).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Неверный логин или пароль",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка проверки учетных данных",
		})
		return
	}

	// Проверяем пароль
	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Неверный логин или пароль",
		})
		return
	}

	// Проверяем, что ИП существует и активно
	var legalEntity models.LegalEntity
	if err := ac.db.Where("id = ? AND is_active = ?", req.LegalEntityID, true).First(&legalEntity).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Указанное ИП не найдено или неактивно",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка проверки ИП",
		})
		return
	}

	// Обновляем время последнего входа
	now := time.Now()
	admin.LastLoginAt = &now
	ac.db.Save(&admin)

	// Устанавливаем ИП для админа, если еще не установлен
	if admin.LegalEntityID == nil {
		admin.LegalEntityID = &req.LegalEntityID
		ac.db.Save(&admin)
	}

	// Генерируем JWT токен
	expiresIn := 24 * time.Hour
	claims := &middleware.JWTClaims{
		UserID:        admin.ID,
		Username:      admin.Username,
		LegalEntityID: req.LegalEntityID,
		IsSuperAdmin:  true,
		Role:          "super_admin",
	}

	token, err := utils.GenerateJWT(ac.jwtSecret, claims, expiresIn)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка генерации токена",
		})
		return
	}

	// Генерируем refresh token
	refreshToken, err := utils.GenerateRefreshToken(ac.jwtSecret, admin.ID, 7*24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка генерации refresh token",
		})
		return
	}

	// Возвращаем ответ
	response := SuperAdminLoginResponse{
		Token:         token,
		RefreshToken:  refreshToken,
		UserID:        admin.ID,
		Username:      admin.Username,
		Email:         "",
		ExpiresAt:     time.Now().Add(expiresIn).Unix(),
		LegalEntityID: req.LegalEntityID,
	}

	c.JSON(http.StatusOK, response)
}

// RefreshToken обрабатывает обновление токена
// POST /api/v1/auth/refresh
func (ac *AuthController) RefreshToken(c *gin.Context) {
	var req RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Неверные параметры запроса",
			"details": err.Error(),
		})
		return
	}

	// Парсим refresh token
	claims, err := utils.ParseJWT(req.RefreshToken, ac.jwtSecret)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Неверный или истекший refresh token",
		})
		return
	}

	// Проверяем, что пользователь существует и активен
	var user models.User
	if err := ac.db.Where("id = ?", claims.UserID).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Пользователь не найден",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка проверки пользователя",
		})
		return
	}

	if user.Status != models.UserStatusActive {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Аккаунт неактивен или заблокирован",
		})
		return
	}

	// Загружаем Staff профиль если есть
	var staffRole string
	if user.Role == models.RoleKitchenStaff || user.Role == models.RoleCourier || user.Role == models.RoleTechnologist || user.Role == models.RoleAdmin {
		var staff models.Staff
		if err := ac.db.Where("user_id = ?", user.ID).First(&staff).Error; err == nil {
			staffRole = staff.RoleName
		}
	}

	// Генерируем новый JWT токен
	expiresIn := 24 * time.Hour
	newClaims := &middleware.JWTClaims{
		UserID:       user.ID,
		Username:     "",
		Email:        "",
		Phone:        user.Phone,
		Role:         string(user.Role),
		StaffRole:    staffRole,
		IsSuperAdmin: false,
	}

	if user.Name != nil {
		newClaims.Username = *user.Name
	}
	if user.Email != nil {
		newClaims.Email = *user.Email
	}

	token, err := utils.GenerateJWT(ac.jwtSecret, newClaims, expiresIn)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка генерации токена",
		})
		return
	}

	// Генерируем новый refresh token
	newRefreshToken, err := utils.GenerateRefreshToken(ac.jwtSecret, user.ID, 7*24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Ошибка генерации refresh token",
		})
		return
	}

	response := LoginResponse{
		Token:        token,
		RefreshToken: newRefreshToken,
		UserID:       user.ID,
		Phone:        user.Phone,
		Role:         string(user.Role),
		StaffRole:    staffRole,
		ExpiresAt:    time.Now().Add(expiresIn).Unix(),
	}

	if user.Name != nil {
		response.Username = *user.Name
	}
	if user.Email != nil {
		response.Email = *user.Email
	}

	c.JSON(http.StatusOK, response)
}

// Logout обрабатывает выход пользователя
// POST /api/v1/auth/logout
func (ac *AuthController) Logout(c *gin.Context) {
	// В будущем можно добавить blacklist токенов в Redis
	// Пока просто возвращаем успех
	c.JSON(http.StatusOK, gin.H{
		"message": "Logged out successfully",
	})
}
