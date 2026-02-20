package repositories

import (
	"context"
	"time"
	"zephyrvpn/order-service/internal/models"
)

// OrderRepository определяет интерфейс для работы с заказами (для тестирования)
type OrderRepository interface {
	// SaveOrder сохраняет заказ в PostgreSQL
	SaveOrder(ctx context.Context, order *models.PizzaOrder) error
	
	// GetOrder получает заказ по ID из PostgreSQL
	GetOrder(ctx context.Context, id string) (*models.PizzaOrder, error)
	
	// GetOrdersByStatus получает заказы по статусу
	GetOrdersByStatus(ctx context.Context, status string) ([]*models.PizzaOrder, error)
	
	// GetActiveOrders получает все активные заказы (для BootstrapState)
	// Статусы: pending, preparing, cooking, ready, delivery
	GetActiveOrders(ctx context.Context) ([]*models.PizzaOrder, error)
	
	// UpdateOrderStatus обновляет статус заказа
	UpdateOrderStatus(ctx context.Context, id string, status string) error
	
	// UpdateOrderBranch обновляет branch_id заказа
	UpdateOrderBranch(ctx context.Context, id string, branchID string) error
}

// RedisRepository определяет интерфейс для работы с Redis (для тестирования)
type RedisRepository interface {
	// SaveActiveOrder сохраняет активный заказ в Redis
	SaveActiveOrder(ctx context.Context, order *models.PizzaOrder) error
	
	// GetActiveOrder получает активный заказ из Redis (с поддержкой Protobuf и JSON)
	GetActiveOrder(ctx context.Context, id string) (*models.PizzaOrder, error)
	
	// GetActiveOrderIDs получает список ID активных заказов
	GetActiveOrderIDs(ctx context.Context, branchID string) ([]string, error)
	
	// RemoveActiveOrder удаляет заказ из активных
	RemoveActiveOrder(ctx context.Context, id string, branchID string) error
	
	// AddToActiveSet добавляет заказ в set активных заказов
	AddToActiveSet(ctx context.Context, id string, branchID string) error
	
	// RemoveFromActiveSet удаляет заказ из set активных заказов
	RemoveFromActiveSet(ctx context.Context, id string, branchID string) error
	
	// Pending Orders методы
	// GetPendingOrderIDs получает список ID отложенных заказов
	GetPendingOrderIDs(ctx context.Context) ([]string, error)
	
	// GetPendingOrder получает отложенный заказ
	GetPendingOrder(ctx context.Context, id string) (*models.PizzaOrder, error)
	
	// RemovePendingOrder удаляет заказ из отложенных
	RemovePendingOrder(ctx context.Context, id string) error
	
	// AddPendingOrder добавляет заказ в отложенные
	AddPendingOrder(ctx context.Context, id string) error
	
	// Проверка существования и счетчики
	// OrderExists проверяет существование заказа в Redis
	OrderExists(ctx context.Context, id string) (bool, error)
	
	// IsOrderActive проверяет, активен ли заказ
	IsOrderActive(ctx context.Context, id string, branchID string) (bool, error)
	
	// IncrementProcessed увеличивает счетчик обработанных заказов
	IncrementProcessed(ctx context.Context) error
	
	// DecrementPending уменьшает счетчик отложенных заказов
	DecrementPending(ctx context.Context) error
	
	// Получение метаданных заказа
	// GetOrderVisibleAt получает VisibleAt заказа
	GetOrderVisibleAt(ctx context.Context, id string) (string, error)
	
	// GetOrderSlotStart получает время начала слота заказа
	GetOrderSlotStart(ctx context.Context, id string) (string, error)
	
	// Низкоуровневые методы для работы с байтами (Protobuf/JSON)
	// GetOrderBytes получает заказ в виде байтов (для Protobuf/JSON парсинга)
	GetOrderBytes(ctx context.Context, id string) ([]byte, error)
	
	// SetOrderBytes сохраняет заказ в виде байтов
	SetOrderBytes(ctx context.Context, id string, data []byte, ttl time.Duration) error
}

