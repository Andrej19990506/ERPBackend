//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"zephyrvpn/order-service/internal/models"
	"zephyrvpn/order-service/internal/repositories"
	"zephyrvpn/order-service/internal/services"
	"zephyrvpn/order-service/test/helpers"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOrderIntegration_CreateAndGet тестирует создание и получение заказа
func TestOrderIntegration_CreateAndGet(t *testing.T) {
	db := helpers.SetupTestDB(t)
	defer helpers.CleanupTestDB(t, db)

	// Создаем репозитории
	orderRepo := repositories.NewOrderRepository(db)
	redisRepo := repositories.NewRedisRepository(nil) // Redis опционален для интеграционных тестов

	// Создаем сервис
	orderService := services.NewOrderService(orderRepo, redisRepo)

	// Создаем тестовый заказ
	orderID := "test-order-" + uuid.New().String()
	order := &models.PizzaOrder{
		ID:         orderID,
		DisplayID:  "ORD-001",
		Items: []models.PizzaItem{
			{
				PizzaName: "Маргарита",
				Quantity:  1,
				Price:     500,
			},
		},
		TotalPrice: 500,
		Status:     "pending",
		CreatedAt:  time.Now(),
		BranchID:   "test-branch-id",
	}

	// Создаем заказ
	err := orderService.CreateOrder(context.Background(), order)
	require.NoError(t, err)

	// Получаем заказ
	retrieved, err := orderService.GetOrder(context.Background(), orderID)
	require.NoError(t, err)
	assert.Equal(t, order.ID, retrieved.ID)
	assert.Equal(t, order.DisplayID, retrieved.DisplayID)
	assert.Equal(t, order.TotalPrice, retrieved.TotalPrice)
	assert.Equal(t, order.Status, retrieved.Status)
	assert.Len(t, retrieved.Items, 1)
	assert.Equal(t, "Маргарита", retrieved.Items[0].PizzaName)
}

// TestOrderIntegration_UpdateStatus тестирует обновление статуса заказа
func TestOrderIntegration_UpdateStatus(t *testing.T) {
	db := helpers.SetupTestDB(t)
	defer helpers.CleanupTestDB(t, db)

	orderRepo := repositories.NewOrderRepository(db)
	redisRepo := repositories.NewRedisRepository(nil)
	orderService := services.NewOrderService(orderRepo, redisRepo)

	// Создаем заказ
	orderID := "test-order-" + uuid.New().String()
	order := &models.PizzaOrder{
		ID:         orderID,
		DisplayID:  "ORD-002",
		Items: []models.PizzaItem{
			{PizzaName: "Пепперони", Quantity: 1, Price: 600},
		},
		TotalPrice: 600,
		Status:     "pending",
		CreatedAt:  time.Now(),
		BranchID:   "test-branch-id",
	}

	err := orderService.CreateOrder(context.Background(), order)
	require.NoError(t, err)

	// Обновляем статус
	err = orderService.UpdateOrderStatus(context.Background(), orderID, "preparing")
	require.NoError(t, err)

	// Проверяем обновленный статус
	updated, err := orderService.GetOrder(context.Background(), orderID)
	require.NoError(t, err)
	assert.Equal(t, "preparing", updated.Status)
}

// TestOrderIntegration_Validation тестирует валидацию заказов
func TestOrderIntegration_Validation(t *testing.T) {
	db := helpers.SetupTestDB(t)
	orderRepo := repositories.NewOrderRepository(db)
	redisRepo := repositories.NewRedisRepository(nil)
	orderService := services.NewOrderService(orderRepo, redisRepo)

	tests := []struct {
		name    string
		order   *models.PizzaOrder
		wantErr bool
	}{
		{
			name:    "nil order",
			order:   nil,
			wantErr: true,
		},
		{
			name: "empty ID",
			order: &models.PizzaOrder{
				ID: "",
			},
			wantErr: true,
		},
		{
			name: "no items",
			order: &models.PizzaOrder{
				ID:    "test-123",
				Items: []models.PizzaItem{},
			},
			wantErr: true,
		},
		{
			name: "valid order",
			order: &models.PizzaOrder{
				ID:         "test-valid-" + uuid.New().String(),
				DisplayID:  "ORD-VALID",
				Items: []models.PizzaItem{
					{PizzaName: "Маргарита", Quantity: 1, Price: 500},
				},
				TotalPrice: 500,
				Status:     "pending",
				CreatedAt:  time.Now(),
				BranchID:   "test-branch-id",
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := orderService.CreateOrder(context.Background(), tt.order)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

