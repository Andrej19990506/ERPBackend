package services

import (
	"context"
	"errors"
	"fmt"

	"zephyrvpn/order-service/internal/models"
	"zephyrvpn/order-service/internal/repositories"
)

// OrderServiceImpl реализует OrderService интерфейс
// Order-service отвечает ТОЛЬКО за создание, хранение и минимальную валидацию заказов
type OrderServiceImpl struct {
	orderRepo repositories.OrderRepository
	redisRepo repositories.RedisRepository
}

// NewOrderService создает новый сервис заказов с dependency injection
func NewOrderService(orderRepo repositories.OrderRepository, redisRepo repositories.RedisRepository) OrderService {
	return &OrderServiceImpl{
		orderRepo: orderRepo,
		redisRepo: redisRepo,
	}
}

// CreateOrder создает новый заказ с минимальной валидацией
// Валидирует только структуру заказа (обязательные поля, формат данных)
// НЕ проверяет остатки, станции, слоты - это делают другие сервисы
func (os *OrderServiceImpl) CreateOrder(ctx context.Context, order *models.PizzaOrder) error {
	// Минимальная валидация структуры заказа
	if err := os.validateOrder(order); err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}

	// Сохраняем заказ
	return os.SaveOrder(ctx, order)
}

// validateOrder выполняет минимальную валидацию заказа
// Проверяет только структуру и обязательные поля
func (os *OrderServiceImpl) validateOrder(order *models.PizzaOrder) error {
	if order == nil {
		return errors.New("order is nil")
	}

	if order.ID == "" {
		return errors.New("order ID is required")
	}

	if len(order.Items) == 0 {
		return errors.New("order must have at least one item")
	}

	// Проверяем каждую позицию
	for i, item := range order.Items {
		if item.PizzaName == "" {
			return fmt.Errorf("item %d: pizza name is required", i)
		}
		if item.Quantity <= 0 {
			return fmt.Errorf("item %d: quantity must be greater than 0", i)
		}
		if item.Price < 0 {
			return fmt.Errorf("item %d: price cannot be negative", i)
		}
	}

	if order.TotalPrice < 0 {
		return errors.New("total price cannot be negative")
	}

	if order.Status == "" {
		order.Status = "pending" // Статус по умолчанию
	}

	return nil
}

// SaveOrder сохраняет заказ в PostgreSQL и Redis
func (os *OrderServiceImpl) SaveOrder(ctx context.Context, order *models.PizzaOrder) error {
	// Сохраняем в PostgreSQL (постоянное хранение)
	if err := os.orderRepo.SaveOrder(ctx, order); err != nil {
		return fmt.Errorf("failed to save order to PostgreSQL: %w", err)
	}

	// Сохраняем в Redis (быстрый доступ для активных заказов)
	if err := os.redisRepo.SaveActiveOrder(ctx, order); err != nil {
		// Логируем ошибку, но не прерываем выполнение (PostgreSQL уже сохранен)
		// TODO: добавить логирование
		_ = err
	}

	return nil
}

// GetOrder получает заказ по ID (сначала из Redis, затем из PostgreSQL)
func (os *OrderServiceImpl) GetOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	// Сначала пробуем получить из Redis (быстрее)
	if order, err := os.redisRepo.GetActiveOrder(ctx, id); err == nil && order != nil {
		return order, nil
	}

	// Если не найден в Redis, получаем из PostgreSQL
	return os.orderRepo.GetOrder(ctx, id)
}

// UpdateOrderStatus обновляет статус заказа
func (os *OrderServiceImpl) UpdateOrderStatus(ctx context.Context, id string, status string) error {
	// Валидация статуса
	validStatuses := map[string]bool{
		"pending":   true,
		"accepted":  true,
		"preparing": true,
		"cooking":   true,
		"ready":     true,
		"delivery":  true,
		"delivered": true,
		"cancelled": true,
	}
	if !validStatuses[status] {
		return fmt.Errorf("invalid status: %s", status)
	}

	// Обновляем в PostgreSQL
	if err := os.orderRepo.UpdateOrderStatus(ctx, id, status); err != nil {
		return fmt.Errorf("failed to update order status in PostgreSQL: %w", err)
	}

	// Обновляем в Redis (если заказ там есть)
	if order, err := os.redisRepo.GetActiveOrder(ctx, id); err == nil && order != nil {
		order.Status = status
		if err := os.redisRepo.SaveActiveOrder(ctx, order); err != nil {
			// Логируем ошибку, но не прерываем выполнение
			_ = err
		}
	}

	return nil
}

// UpdateOrderBranch обновляет branch_id заказа
func (os *OrderServiceImpl) UpdateOrderBranch(ctx context.Context, id string, branchID string) error {
	// Обновляем в PostgreSQL
	if err := os.orderRepo.UpdateOrderBranch(ctx, id, branchID); err != nil {
		return fmt.Errorf("failed to update order branch in PostgreSQL: %w", err)
	}

	// Обновляем в Redis (если заказ там есть)
	if order, err := os.redisRepo.GetActiveOrder(ctx, id); err == nil && order != nil {
		order.BranchID = branchID
		if err := os.redisRepo.SaveActiveOrder(ctx, order); err != nil {
			// Логируем ошибку, но не прерываем выполнение
			_ = err
		}
	}

	return nil
}

