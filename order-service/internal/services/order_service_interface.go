package services

import (
	"context"
	"zephyrvpn/order-service/internal/models"
)

// OrderService определяет интерфейс для бизнес-логики заказов
// Order-service отвечает ТОЛЬКО за создание, хранение и минимальную валидацию заказов
type OrderService interface {
	// CreateOrder создает новый заказ с минимальной валидацией
	// Валидирует только структуру заказа (обязательные поля, формат данных)
	// НЕ проверяет остатки, станции, слоты - это делают другие сервисы
	CreateOrder(ctx context.Context, order *models.PizzaOrder) error
	
	// SaveOrder сохраняет заказ в PostgreSQL и Redis
	SaveOrder(ctx context.Context, order *models.PizzaOrder) error
	
	// GetOrder получает заказ по ID (сначала из Redis, затем из PostgreSQL)
	GetOrder(ctx context.Context, id string) (*models.PizzaOrder, error)
	
	// UpdateOrderStatus обновляет статус заказа
	UpdateOrderStatus(ctx context.Context, id string, status string) error
	
	// UpdateOrderBranch обновляет branch_id заказа
	UpdateOrderBranch(ctx context.Context, id string, branchID string) error
}

