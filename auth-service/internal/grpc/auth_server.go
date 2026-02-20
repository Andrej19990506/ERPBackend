package grpc

import (
	"context"

	"zephyrvpn/auth-service/internal/pb"
	"zephyrvpn/auth-service/internal/services"
)

// AuthServer реализует gRPC сервис для авторизации (только вызовы сервисов)
type AuthServer struct {
	pb.UnimplementedAuthServiceServer
	service   *services.AuthService
	jwtSecret string
}

// NewAuthServer создает новый gRPC сервер
func NewAuthServer(service *services.AuthService, jwtSecret string) *AuthServer {
	return &AuthServer{
		service:   service,
		jwtSecret: jwtSecret,
	}
}

// ValidateToken проверяет JWT токен
func (s *AuthServer) ValidateToken(ctx context.Context, req *pb.ValidateTokenRequest) (*pb.ValidateTokenResponse, error) {
	// Вызываем сервис (бизнес-логика в сервисе)
	claims, err := s.service.ValidateToken(req.Token)
	if err != nil {
		return &pb.ValidateTokenResponse{
			Valid: false,
			Error: err.Error(),
		}, nil
	}

	return &pb.ValidateTokenResponse{
		Valid:        true,
		UserId:       claims.UserID,
		Role:         claims.Role,
		StaffRole:    claims.StaffRole,
		IsSuperAdmin: claims.IsSuperAdmin,
	}, nil
}

// GetUserInfo возвращает информацию о пользователе по токену
func (s *AuthServer) GetUserInfo(ctx context.Context, req *pb.GetUserInfoRequest) (*pb.GetUserInfoResponse, error) {
	// Вызываем сервис (бизнес-логика в сервисе)
	userInfo, err := s.service.GetUserInfo(req.Token)
	if err != nil {
		return &pb.GetUserInfoResponse{
			Valid: false,
			Error: err.Error(),
		}, nil
	}

	return &pb.GetUserInfoResponse{
		Valid:         true,
		UserId:        userInfo.UserID,
		Username:      userInfo.Username,
		Email:         userInfo.Email,
		Phone:         userInfo.Phone,
		Role:          userInfo.Role,
		StaffRole:     userInfo.StaffRole,
		LegalEntityId: userInfo.LegalEntityID,
		IsSuperAdmin:  userInfo.IsSuperAdmin,
	}, nil
}

// CheckPermission проверяет, имеет ли пользователь определенное право
func (s *AuthServer) CheckPermission(ctx context.Context, req *pb.CheckPermissionRequest) (*pb.CheckPermissionResponse, error) {
	// Вызываем сервис (бизнес-логика в сервисе)
	allowed, claims, err := s.service.CheckPermission(req.Token, req.RequiredRoles, req.RequiredStaffRoles)
	if err != nil {
		return &pb.CheckPermissionResponse{
			Allowed: false,
			Error:   err.Error(),
		}, nil
	}

	if !allowed {
		return &pb.CheckPermissionResponse{
			Allowed: false,
			Error:   "insufficient permissions",
		}, nil
	}

	return &pb.CheckPermissionResponse{
		Allowed:   true,
		UserId:    claims.UserID,
		Role:      claims.Role,
		StaffRole: claims.StaffRole,
	}, nil
}
