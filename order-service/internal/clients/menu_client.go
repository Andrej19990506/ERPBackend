package clients

import (
	"context"
	"log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	menupb "zephyrvpn/order-service/internal/pb"
)

// MenuClient - gRPC клиент для получения меню из menu-service
type MenuClient struct {
	conn   *grpc.ClientConn
	client menupb.MenuServiceClient
}

// NewMenuClient создает новый gRPC клиент для menu-service
func NewMenuClient(menuServiceAddr string) (*MenuClient, error) {
	conn, err := grpc.NewClient(menuServiceAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}

	return &MenuClient{
		conn:   conn,
		client: menupb.NewMenuServiceClient(conn),
	}, nil
}

// Close закрывает соединение
func (c *MenuClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// ValidatePizza проверяет существование пиццы в меню (для валидации заказов)
// Возвращает ТОЛЬКО минимальные данные (PizzaInfo) - не все поля Pizza
func (c *MenuClient) ValidatePizza(ctx context.Context, pizzaName string) (bool, *menupb.PizzaInfo, error) {
	resp, err := c.client.ValidatePizza(ctx, &menupb.ValidatePizzaRequest{
		PizzaName: pizzaName,
	})
	if err != nil {
		log.Printf("⚠️ MenuClient.ValidatePizza error for %s: %v", pizzaName, err)
		return false, nil, err
	}

	return resp.Exists, resp.Pizza, nil
}

// ValidateExtra проверяет существование допа в меню
// Возвращает ТОЛЬКО минимальные данные (ExtraInfo) - не все поля Extra
func (c *MenuClient) ValidateExtra(ctx context.Context, extraName string) (bool, *menupb.ExtraInfo, error) {
	resp, err := c.client.ValidateExtra(ctx, &menupb.ValidateExtraRequest{
		ExtraName: extraName,
	})
	if err != nil {
		log.Printf("⚠️ MenuClient.ValidateExtra error for %s: %v", extraName, err)
		return false, nil, err
	}

	return resp.Exists, resp.Extra, nil
}

// GetPizza получает минимальную информацию о пицце (только для order-service)
func (c *MenuClient) GetPizza(ctx context.Context, pizzaName string) (*menupb.PizzaInfo, error) {
	exists, pizzaInfo, err := c.ValidatePizza(ctx, pizzaName)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	return pizzaInfo, nil
}

