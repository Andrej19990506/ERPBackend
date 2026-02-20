package clients

import (
	"context"
	"zephyrvpn/order-service/internal/models"
)

// KafkaClient определяет интерфейс для работы с Kafka (для тестирования)
type KafkaClient interface {
	// PublishOrder публикует заказ в Kafka topic
	PublishOrder(ctx context.Context, order *models.PizzaOrder) error
	
	// ConsumeOrders начинает потребление заказов из Kafka
	ConsumeOrders(ctx context.Context, handler func(order *models.PizzaOrder) error) error
}

// TemporalClient определяет интерфейс для работы с Temporal (для тестирования)
type TemporalClient interface {
	// ScheduleOrder планирует заказ через Temporal workflow
	ScheduleOrder(ctx context.Context, order *models.PizzaOrder) error
	
	// ActivateOrder активирует заказ через Temporal activity
	ActivateOrder(ctx context.Context, orderID string) error
}

