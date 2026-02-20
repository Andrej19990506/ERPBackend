package clients

import (
	"context"

	"google.golang.org/grpc"
	authpb "zephyrvpn/nomenclature-service/internal/pb"
)

// AuthClient - gRPC клиент для auth-service
type AuthClient struct {
	conn   *grpc.ClientConn
	client authpb.AuthServiceClient
}

// NewAuthClient создает новый gRPC клиент для auth-service
func NewAuthClient(conn *grpc.ClientConn) *AuthClient {
	return &AuthClient{
		conn:   conn,
		client: authpb.NewAuthServiceClient(conn),
	}
}

// ValidateToken проверяет JWT токен
func (c *AuthClient) ValidateToken(ctx context.Context, token string) (*authpb.ValidateTokenResponse, error) {
	return c.client.ValidateToken(ctx, &authpb.ValidateTokenRequest{
		Token: token,
	})
}

// GetUserInfo получает информацию о пользователе
func (c *AuthClient) GetUserInfo(ctx context.Context, token string) (*authpb.GetUserInfoResponse, error) {
	return c.client.GetUserInfo(ctx, &authpb.GetUserInfoRequest{
		Token: token,
	})
}

// CheckPermission проверяет права доступа
func (c *AuthClient) CheckPermission(ctx context.Context, token string, requiredRoles []string, requiredStaffRoles []string) (*authpb.CheckPermissionResponse, error) {
	return c.client.CheckPermission(ctx, &authpb.CheckPermissionRequest{
		Token:             token,
		RequiredRoles:     requiredRoles,
		RequiredStaffRoles: requiredStaffRoles,
	})
}

// Close закрывает соединение
func (c *AuthClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

