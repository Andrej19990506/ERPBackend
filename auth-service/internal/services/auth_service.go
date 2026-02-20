package services

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"zephyrvpn/auth-service/internal/middleware"
	"zephyrvpn/auth-service/internal/models"
	"zephyrvpn/auth-service/internal/utils"
)

// AuthService предоставляет методы для авторизации (бизнес-логика)
type AuthService struct {
	db        *gorm.DB
	redis     *redis.Client
	jwtSecret string
}

// NewAuthService создает новый сервис авторизации
func NewAuthService(db *gorm.DB, redis *redis.Client, jwtSecret string) *AuthService {
	return &AuthService{
		db:        db,
		redis:     redis,
		jwtSecret: jwtSecret,
	}
}

// LoginUser выполняет вход пользователя
func (s *AuthService) LoginUser(phone, password string) (*LoginResponse, error) {
	var user models.User
	if err := s.db.Where("phone = ?", phone).Preload("Staff").First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, errors.New("неверный телефон или пароль")
		}
		return nil, err
	}

	if user.Status != models.UserStatusActive {
		return nil, errors.New("аккаунт неактивен или заблокирован")
	}

	if user.PasswordHash == nil {
		return nil, errors.New("пароль не установлен")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("неверный телефон или пароль")
	}

	// Загружаем Staff роль если есть
	var staffRole string
	if user.Staff != nil {
		staffRole = user.Staff.RoleName
	}

	// Генерируем JWT токен
	expiresIn := 24 * time.Hour
	claims := &middleware.JWTClaims{
		UserID:       user.ID,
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

	token, err := utils.GenerateJWT(s.jwtSecret, claims, expiresIn)
	if err != nil {
		return nil, err
	}

	refreshToken, err := utils.GenerateRefreshToken(s.jwtSecret, user.ID, 7*24*time.Hour)
	if err != nil {
		return nil, err
	}

	// Сохраняем сессию в Redis
	if s.redis != nil {
		sessionKey := "auth:session:" + user.ID
		s.redis.Set(context.Background(), sessionKey, token, expiresIn)
	}

	return &LoginResponse{
		Token:        token,
		RefreshToken: refreshToken,
		UserID:       user.ID,
		Phone:        user.Phone,
		Role:         string(user.Role),
		StaffRole:    staffRole,
		ExpiresAt:    time.Now().Add(expiresIn).Unix(),
	}, nil
}

// LoginSuperAdmin выполняет вход SuperAdmin
func (s *AuthService) LoginSuperAdmin(username, password, legalEntityID string) (*SuperAdminLoginResponse, error) {
	var admin models.SuperAdmin
	if err := s.db.Where("username = ? AND is_active = ?", username, true).First(&admin).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, errors.New("неверный логин или пароль")
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("неверный логин или пароль")
	}

	// Проверяем LegalEntity
	var legalEntity LegalEntity
	if err := s.db.Where("id = ? AND is_active = ?", legalEntityID, true).First(&legalEntity).Error; err != nil {
		return nil, errors.New("указанное ИП не найдено или неактивно")
	}

	// Обновляем время последнего входа
	now := time.Now()
	admin.LastLoginAt = &now
	if admin.LegalEntityID == nil {
		admin.LegalEntityID = &legalEntityID
	}
	s.db.Save(&admin)

	// Генерируем JWT токен
	expiresIn := 24 * time.Hour
	claims := &middleware.JWTClaims{
		UserID:        admin.ID,
		Username:      admin.Username,
		LegalEntityID: legalEntityID,
		IsSuperAdmin:  true,
		Role:          "super_admin",
	}

	token, err := utils.GenerateJWT(s.jwtSecret, claims, expiresIn)
	if err != nil {
		return nil, err
	}

	refreshToken, err := utils.GenerateRefreshToken(s.jwtSecret, admin.ID, 7*24*time.Hour)
	if err != nil {
		return nil, err
	}

	return &SuperAdminLoginResponse{
		Token:         token,
		RefreshToken:  refreshToken,
		UserID:        admin.ID,
		Username:      admin.Username,
		ExpiresAt:     time.Now().Add(expiresIn).Unix(),
		LegalEntityID: legalEntityID,
	}, nil
}

// ValidateToken проверяет JWT токен
func (s *AuthService) ValidateToken(tokenString string) (*middleware.JWTClaims, error) {
	claims, err := utils.ParseJWT(tokenString, s.jwtSecret)
	if err != nil {
		return nil, err
	}

	// Проверяем срок действия
	if claims.ExpiresAt != nil && claims.ExpiresAt.Time.Before(time.Now()) {
		return nil, errors.New("токен истек")
	}

	// Проверяем в Redis blacklist
	if s.redis != nil {
		blacklistKey := "auth:blacklist:" + tokenString
		exists, _ := s.redis.Exists(context.Background(), blacklistKey).Result()
		if exists > 0 {
			return nil, errors.New("токен в blacklist")
		}
	}

	return claims, nil
}

// GetUserInfo возвращает информацию о пользователе по токену
func (s *AuthService) GetUserInfo(tokenString string) (*UserInfo, error) {
	claims, err := s.ValidateToken(tokenString)
	if err != nil {
		return nil, err
	}

	info := &UserInfo{
		UserID:        claims.UserID,
		Username:      claims.Username,
		Email:         claims.Email,
		Phone:         claims.Phone,
		Role:          claims.Role,
		StaffRole:     claims.StaffRole,
		LegalEntityID: claims.LegalEntityID,
		IsSuperAdmin:  claims.IsSuperAdmin,
	}

	return info, nil
}

// CheckPermission проверяет, имеет ли пользователь определенное право
func (s *AuthService) CheckPermission(tokenString string, requiredRoles []string, requiredStaffRoles []string) (bool, *middleware.JWTClaims, error) {
	claims, err := s.ValidateToken(tokenString)
	if err != nil {
		return false, nil, err
	}

	// SuperAdmin имеет доступ ко всему
	if claims.IsSuperAdmin {
		return true, claims, nil
	}

	// Проверяем User.Role
	for _, requiredRole := range requiredRoles {
		if claims.Role == requiredRole {
			return true, claims, nil
		}
	}

	// Проверяем Staff.RoleName
	for _, requiredStaffRole := range requiredStaffRoles {
		if claims.StaffRole == requiredStaffRole {
			return true, claims, nil
		}
	}

	return false, claims, nil
}

// Logout добавляет токен в blacklist
func (s *AuthService) Logout(tokenString string) error {
	if s.redis != nil {
		claims, err := utils.ParseJWT(tokenString, s.jwtSecret)
		if err != nil {
			return err
		}

		// Добавляем в blacklist до истечения токена
		if claims.ExpiresAt != nil {
			ttl := time.Until(claims.ExpiresAt.Time)
			if ttl > 0 {
				blacklistKey := "auth:blacklist:" + tokenString
				s.redis.Set(context.Background(), blacklistKey, "1", ttl)
			}
		}
	}
	return nil
}

// RefreshToken обновляет токен
func (s *AuthService) RefreshToken(refreshTokenString string) (*LoginResponse, error) {
	claims, err := utils.ParseJWT(refreshTokenString, s.jwtSecret)
	if err != nil {
		return nil, errors.New("неверный или истекший refresh token")
	}

	// Проверяем, что пользователь существует
	var user models.User
	if err := s.db.Where("id = ?", claims.UserID).Preload("Staff").First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, errors.New("пользователь не найден")
		}
		return nil, err
	}

	if user.Status != models.UserStatusActive {
		return nil, errors.New("аккаунт неактивен или заблокирован")
	}

	// Загружаем Staff роль если есть
	var staffRole string
	if user.Staff != nil {
		staffRole = user.Staff.RoleName
	}

	// Генерируем новый JWT токен
	expiresIn := 24 * time.Hour
	newClaims := &middleware.JWTClaims{
		UserID:       user.ID,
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

	token, err := utils.GenerateJWT(s.jwtSecret, newClaims, expiresIn)
	if err != nil {
		return nil, err
	}

	newRefreshToken, err := utils.GenerateRefreshToken(s.jwtSecret, user.ID, 7*24*time.Hour)
	if err != nil {
		return nil, err
	}

	return &LoginResponse{
		Token:        token,
		RefreshToken: newRefreshToken,
		UserID:       user.ID,
		Phone:        user.Phone,
		Role:         string(user.Role),
		StaffRole:    staffRole,
		ExpiresAt:    time.Now().Add(expiresIn).Unix(),
	}, nil
}

// DTOs (Data Transfer Objects)

// LoginResponse представляет ответ на вход
type LoginResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
	UserID       string `json:"user_id"`
	Username     string `json:"username,omitempty"`
	Email        string `json:"email,omitempty"`
	Phone        string `json:"phone"`
	Role         string `json:"role"`
	StaffRole    string `json:"staff_role,omitempty"`
	ExpiresAt    int64  `json:"expires_at"`
}

// SuperAdminLoginResponse представляет ответ на вход SuperAdmin
type SuperAdminLoginResponse struct {
	Token         string `json:"token"`
	RefreshToken  string `json:"refresh_token"`
	UserID        string `json:"user_id"`
	Username      string `json:"username"`
	ExpiresAt     int64  `json:"expires_at"`
	LegalEntityID string `json:"legal_entity_id"`
}

// UserInfo представляет информацию о пользователе
type UserInfo struct {
	UserID        string `json:"user_id"`
	Username      string `json:"username,omitempty"`
	Email         string `json:"email,omitempty"`
	Phone         string `json:"phone"`
	Role          string `json:"role"`
	StaffRole     string `json:"staff_role,omitempty"`
	LegalEntityID string `json:"legal_entity_id,omitempty"`
	IsSuperAdmin  bool   `json:"is_super_admin"`
}

// LegalEntity - модель для проверки
type LegalEntity struct {
	ID       string `gorm:"type:uuid;primaryKey"`
	IsActive bool   `gorm:"default:true"`
}

func (LegalEntity) TableName() string {
	return "legal_entities"
}
