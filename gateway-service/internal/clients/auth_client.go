package clients

import (
	"context"

	"google.golang.org/grpc"
	"zephyrvpn/gateway-service/internal/pb"
)

// AuthClient - gRPC клиент для auth-service (только вызовы)
type AuthClient struct {
	client pb.AuthServiceClient
}

// NewAuthClient создает новый gRPC клиент
func NewAuthClient(conn *grpc.ClientConn) *AuthClient {
	return &AuthClient{
		client: pb.NewAuthServiceClient(conn),
	}
}

// ValidateToken проверяет токен
func (c *AuthClient) ValidateToken(ctx context.Context, token string) (*pb.ValidateTokenResponse, error) {
	return c.client.ValidateToken(ctx, &pb.ValidateTokenRequest{
		Token: token,
	})
}

// GetUserInfo получает информацию о пользователе
func (c *AuthClient) GetUserInfo(ctx context.Context, token string) (*pb.GetUserInfoResponse, error) {
	return c.client.GetUserInfo(ctx, &pb.GetUserInfoRequest{
		Token: token,
	})
}

// CheckPermission проверяет права доступа
func (c *AuthClient) CheckPermission(ctx context.Context, token string, requiredRoles []string, requiredStaffRoles []string) (*pb.CheckPermissionResponse, error) {
	return c.client.CheckPermission(ctx, &pb.CheckPermissionRequest{
		Token:              token,
		RequiredRoles:      requiredRoles,
		RequiredStaffRoles: requiredStaffRoles,
	})
}

