package services

import (
	"context"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"zephyrvpn/gateway-service/internal/clients"
)

// AuthService - клиент для взаимодействия с auth-service (бизнес-логика)
type AuthService struct {
	client *clients.AuthClient
}

// NewAuthService создает новый сервис авторизации
func NewAuthService(authServiceGRPC string) *AuthService {
	// Подключаемся к auth-service через gRPC
	conn, err := grpc.NewClient(
		authServiceGRPC,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithTimeout(5*time.Second),
	)
	if err != nil {
		log.Printf("⚠️ Failed to connect to auth-service: %v", err)
		return nil
	}

	client := clients.NewAuthClient(conn)
	return &AuthService{
		client: client,
	}
}

// ValidateToken проверяет JWT токен через auth-service
func (s *AuthService) ValidateToken(ctx context.Context, token string) (*TokenInfo, error) {
	if s.client == nil {
		return nil, ErrAuthServiceUnavailable
	}

	resp, err := s.client.ValidateToken(ctx, token)
	if err != nil {
		return nil, err
	}

	if !resp.Valid {
		return nil, ErrInvalidToken
	}

	return &TokenInfo{
		UserID:       resp.UserId,
		Role:         resp.Role,
		StaffRole:    resp.StaffRole,
		IsSuperAdmin: resp.IsSuperAdmin,
	}, nil
}

// GetUserInfo получает информацию о пользователе через auth-service
func (s *AuthService) GetUserInfo(ctx context.Context, token string) (*UserInfo, error) {
	if s.client == nil {
		return nil, ErrAuthServiceUnavailable
	}

	resp, err := s.client.GetUserInfo(ctx, token)
	if err != nil {
		return nil, err
	}

	if !resp.Valid {
		return nil, ErrInvalidToken
	}

	return &UserInfo{
		UserID:        resp.UserId,
		Username:      resp.Username,
		Email:         resp.Email,
		Phone:         resp.Phone,
		Role:          resp.Role,
		StaffRole:     resp.StaffRole,
		LegalEntityID: resp.LegalEntityId,
		IsSuperAdmin:  resp.IsSuperAdmin,
	}, nil
}

// CheckPermission проверяет права доступа через auth-service
func (s *AuthService) CheckPermission(ctx context.Context, token string, requiredRoles []string, requiredStaffRoles []string) (bool, *TokenInfo, error) {
	if s.client == nil {
		return false, nil, ErrAuthServiceUnavailable
	}

	resp, err := s.client.CheckPermission(ctx, token, requiredRoles, requiredStaffRoles)
	if err != nil {
		return false, nil, err
	}

	if !resp.Allowed {
		return false, nil, ErrInsufficientPermissions
	}

	return true, &TokenInfo{
		UserID:    resp.UserId,
		Role:      resp.Role,
		StaffRole: resp.StaffRole,
	}, nil
}

// DTOs
type TokenInfo struct {
	UserID       string
	Role         string
	StaffRole    string
	IsSuperAdmin bool
}

type UserInfo struct {
	UserID        string
	Username      string
	Email         string
	Phone         string
	Role          string
	StaffRole     string
	LegalEntityID string
	IsSuperAdmin  bool
}

// Errors
var (
	ErrAuthServiceUnavailable = &ServiceError{Message: "Auth service is unavailable"}
	ErrInvalidToken           = &ServiceError{Message: "Invalid or expired token"}
	ErrInsufficientPermissions = &ServiceError{Message: "Insufficient permissions"}
)

type ServiceError struct {
	Message string
}

func (e *ServiceError) Error() string {
	return e.Message
}

