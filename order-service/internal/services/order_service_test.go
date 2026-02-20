package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"zephyrvpn/order-service/internal/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// MockOrderRepository - мок для OrderRepository
type MockOrderRepository struct {
	mock.Mock
}

func (m *MockOrderRepository) SaveOrder(ctx context.Context, order *models.PizzaOrder) error {
	args := m.Called(ctx, order)
	return args.Error(0)
}

func (m *MockOrderRepository) GetOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.PizzaOrder), args.Error(1)
}

func (m *MockOrderRepository) GetOrdersByStatus(ctx context.Context, status string) ([]*models.PizzaOrder, error) {
	args := m.Called(ctx, status)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.PizzaOrder), args.Error(1)
}

func (m *MockOrderRepository) GetActiveOrders(ctx context.Context) ([]*models.PizzaOrder, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*models.PizzaOrder), args.Error(1)
}

func (m *MockOrderRepository) UpdateOrderStatus(ctx context.Context, id string, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

// MockRedisRepository - мок для RedisRepository
type MockRedisRepository struct {
	mock.Mock
}

func (m *MockRedisRepository) SaveActiveOrder(ctx context.Context, order *models.PizzaOrder) error {
	args := m.Called(ctx, order)
	return args.Error(0)
}

func (m *MockRedisRepository) GetActiveOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.PizzaOrder), args.Error(1)
}

func (m *MockRedisRepository) GetActiveOrderIDs(ctx context.Context, branchID string) ([]string, error) {
	args := m.Called(ctx, branchID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockRedisRepository) RemoveActiveOrder(ctx context.Context, id string, branchID string) error {
	args := m.Called(ctx, id, branchID)
	return args.Error(0)
}

func (m *MockRedisRepository) AddToActiveSet(ctx context.Context, id string, branchID string) error {
	args := m.Called(ctx, id, branchID)
	return args.Error(0)
}

func (m *MockRedisRepository) RemoveFromActiveSet(ctx context.Context, id string, branchID string) error {
	args := m.Called(ctx, id, branchID)
	return args.Error(0)
}

func (m *MockRedisRepository) GetPendingOrderIDs(ctx context.Context) ([]string, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockRedisRepository) GetPendingOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.PizzaOrder), args.Error(1)
}

func (m *MockRedisRepository) RemovePendingOrder(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockRedisRepository) AddPendingOrder(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockRedisRepository) OrderExists(ctx context.Context, id string) (bool, error) {
	args := m.Called(ctx, id)
	return args.Bool(0), args.Error(1)
}

func (m *MockRedisRepository) IsOrderActive(ctx context.Context, id string, branchID string) (bool, error) {
	args := m.Called(ctx, id, branchID)
	return args.Bool(0), args.Error(1)
}

func (m *MockRedisRepository) IncrementProcessed(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockRedisRepository) DecrementPending(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}

func (m *MockRedisRepository) GetOrderVisibleAt(ctx context.Context, id string) (string, error) {
	args := m.Called(ctx, id)
	return args.String(0), args.Error(1)
}

func (m *MockRedisRepository) GetOrderSlotStart(ctx context.Context, id string) (string, error) {
	args := m.Called(ctx, id)
	return args.String(0), args.Error(1)
}

func (m *MockRedisRepository) GetOrderBytes(ctx context.Context, id string) ([]byte, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]byte), args.Error(1)
}

func (m *MockRedisRepository) SetOrderBytes(ctx context.Context, id string, data []byte, ttl time.Duration) error {
	args := m.Called(ctx, id, data, ttl)
	return args.Error(0)
}

// TestOrderService_CreateOrder_ValidOrder тестирует создание валидного заказа
func TestOrderService_CreateOrder_ValidOrder(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	order := &models.PizzaOrder{
		ID:         "test-order-123",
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
	}

	mockOrderRepo.On("SaveOrder", mock.Anything, order).Return(nil)
	mockRedisRepo.On("SaveActiveOrder", mock.Anything, order).Return(nil)

	err := service.CreateOrder(context.Background(), order)

	require.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
	mockRedisRepo.AssertExpectations(t)
}

// TestOrderService_CreateOrder_InvalidOrder тестирует создание невалидного заказа
func TestOrderService_CreateOrder_InvalidOrder(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	tests := []struct {
		name    string
		order   *models.PizzaOrder
		wantErr string
	}{
		{
			name:    "nil order",
			order:   nil,
			wantErr: "validation failed: order is nil",
		},
		{
			name: "empty ID",
			order: &models.PizzaOrder{
				ID: "",
			},
			wantErr: "validation failed: order ID is required",
		},
		{
			name: "no items",
			order: &models.PizzaOrder{
				ID:    "test-123",
				Items: []models.PizzaItem{},
			},
			wantErr: "validation failed: order must have at least one item",
		},
		{
			name: "empty pizza name",
			order: &models.PizzaOrder{
				ID: "test-123",
				Items: []models.PizzaItem{
					{PizzaName: "", Quantity: 1},
				},
			},
			wantErr: "validation failed: item 0: pizza name is required",
		},
		{
			name: "invalid quantity",
			order: &models.PizzaOrder{
				ID: "test-123",
				Items: []models.PizzaItem{
					{PizzaName: "Маргарита", Quantity: 0},
				},
			},
			wantErr: "validation failed: item 0: quantity must be greater than 0",
		},
		{
			name: "negative price",
			order: &models.PizzaOrder{
				ID: "test-123",
				Items: []models.PizzaItem{
					{PizzaName: "Маргарита", Quantity: 1, Price: -100},
				},
			},
			wantErr: "validation failed: item 0: price cannot be negative",
		},
		{
			name: "negative total price",
			order: &models.PizzaOrder{
				ID:         "test-123",
				TotalPrice: -100,
				Items: []models.PizzaItem{
					{PizzaName: "Маргарита", Quantity: 1, Price: 500},
				},
			},
			wantErr: "validation failed: total price cannot be negative",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := service.CreateOrder(context.Background(), tt.order)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

// TestOrderService_GetOrder_FromRedis тестирует получение заказа из Redis
func TestOrderService_GetOrder_FromRedis(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	expectedOrder := &models.PizzaOrder{
		ID:         orderID,
		DisplayID:  "ORD-001",
		TotalPrice: 500,
		Status:     "pending",
	}

	mockRedisRepo.On("GetActiveOrder", mock.Anything, orderID).Return(expectedOrder, nil)

	order, err := service.GetOrder(context.Background(), orderID)

	require.NoError(t, err)
	assert.Equal(t, expectedOrder, order)
	mockRedisRepo.AssertExpectations(t)
	mockOrderRepo.AssertNotCalled(t, "GetOrder")
}

// TestOrderService_GetOrder_FromPostgreSQL тестирует получение заказа из PostgreSQL
func TestOrderService_GetOrder_FromPostgreSQL(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	expectedOrder := &models.PizzaOrder{
		ID:         orderID,
		DisplayID:  "ORD-001",
		TotalPrice: 500,
		Status:     "pending",
	}

	mockRedisRepo.On("GetActiveOrder", mock.Anything, orderID).Return(nil, errors.New("not found"))
	mockOrderRepo.On("GetOrder", mock.Anything, orderID).Return(expectedOrder, nil)

	order, err := service.GetOrder(context.Background(), orderID)

	require.NoError(t, err)
	assert.Equal(t, expectedOrder, order)
	mockRedisRepo.AssertExpectations(t)
	mockOrderRepo.AssertExpectations(t)
}

// TestOrderService_UpdateOrderStatus_ValidStatus тестирует обновление статуса заказа
func TestOrderService_UpdateOrderStatus_ValidStatus(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	newStatus := "preparing"
	existingOrder := &models.PizzaOrder{
		ID:     orderID,
		Status: "pending",
	}

	mockOrderRepo.On("UpdateOrderStatus", mock.Anything, orderID, newStatus).Return(nil)
	mockRedisRepo.On("GetActiveOrder", mock.Anything, orderID).Return(existingOrder, nil)
	mockRedisRepo.On("SaveActiveOrder", mock.Anything, mock.MatchedBy(func(order *models.PizzaOrder) bool {
		return order.ID == orderID && order.Status == newStatus
	})).Return(nil)

	err := service.UpdateOrderStatus(context.Background(), orderID, newStatus)

	require.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
	mockRedisRepo.AssertExpectations(t)
}

// TestOrderService_UpdateOrderStatus_InvalidStatus тестирует обновление с невалидным статусом
func TestOrderService_UpdateOrderStatus_InvalidStatus(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	invalidStatus := "invalid_status"

	err := service.UpdateOrderStatus(context.Background(), orderID, invalidStatus)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid status")
	mockOrderRepo.AssertNotCalled(t, "UpdateOrderStatus")
}

// TestOrderService_NewOrderService тестирует создание нового сервиса
func TestOrderService_NewOrderService(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)

	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	require.NotNil(t, service)
	impl, ok := service.(*OrderServiceImpl)
	require.True(t, ok)
	assert.Equal(t, mockOrderRepo, impl.orderRepo)
	assert.Equal(t, mockRedisRepo, impl.redisRepo)
}

// TestOrderService_SaveOrder_PostgreSQLError тестирует ошибку при сохранении в PostgreSQL
func TestOrderService_SaveOrder_PostgreSQLError(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	order := &models.PizzaOrder{
		ID:         "test-order-123",
		DisplayID:  "ORD-001",
		Items: []models.PizzaItem{
			{PizzaName: "Маргарита", Quantity: 1, Price: 500},
		},
		TotalPrice: 500,
		Status:     "pending",
		CreatedAt:  time.Now(),
	}

	mockOrderRepo.On("SaveOrder", mock.Anything, order).Return(errors.New("database error"))

	err := service.SaveOrder(context.Background(), order)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to save order to PostgreSQL")
	mockOrderRepo.AssertExpectations(t)
	mockRedisRepo.AssertNotCalled(t, "SaveActiveOrder")
}

// TestOrderService_SaveOrder_RedisError тестирует ошибку при сохранении в Redis (игнорируется)
func TestOrderService_SaveOrder_RedisError(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	order := &models.PizzaOrder{
		ID:         "test-order-123",
		DisplayID:  "ORD-001",
		Items: []models.PizzaItem{
			{PizzaName: "Маргарита", Quantity: 1, Price: 500},
		},
		TotalPrice: 500,
		Status:     "pending",
		CreatedAt:  time.Now(),
	}

	mockOrderRepo.On("SaveOrder", mock.Anything, order).Return(nil)
	mockRedisRepo.On("SaveActiveOrder", mock.Anything, order).Return(errors.New("redis error"))

	// Ошибка Redis игнорируется, поэтому не должно быть ошибки
	err := service.SaveOrder(context.Background(), order)

	require.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
	mockRedisRepo.AssertExpectations(t)
}

// TestOrderService_GetOrder_RedisError тестирует получение заказа когда Redis возвращает ошибку
func TestOrderService_GetOrder_RedisError(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	expectedOrder := &models.PizzaOrder{
		ID:         orderID,
		DisplayID:  "ORD-001",
		TotalPrice: 500,
		Status:     "pending",
	}

	mockRedisRepo.On("GetActiveOrder", mock.Anything, orderID).Return(nil, errors.New("redis error"))
	mockOrderRepo.On("GetOrder", mock.Anything, orderID).Return(expectedOrder, nil)

	order, err := service.GetOrder(context.Background(), orderID)

	require.NoError(t, err)
	assert.Equal(t, expectedOrder, order)
	mockRedisRepo.AssertExpectations(t)
	mockOrderRepo.AssertExpectations(t)
}

// TestOrderService_GetOrder_RedisNil тестирует получение заказа когда Redis возвращает nil
func TestOrderService_GetOrder_RedisNil(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	expectedOrder := &models.PizzaOrder{
		ID:         orderID,
		DisplayID:  "ORD-001",
		TotalPrice: 500,
		Status:     "pending",
	}

	mockRedisRepo.On("GetActiveOrder", mock.Anything, orderID).Return(nil, nil)
	mockOrderRepo.On("GetOrder", mock.Anything, orderID).Return(expectedOrder, nil)

	order, err := service.GetOrder(context.Background(), orderID)

	require.NoError(t, err)
	assert.Equal(t, expectedOrder, order)
	mockRedisRepo.AssertExpectations(t)
	mockOrderRepo.AssertExpectations(t)
}

// TestOrderService_UpdateOrderStatus_AllValidStatuses тестирует все валидные статусы
func TestOrderService_UpdateOrderStatus_AllValidStatuses(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	validStatuses := []string{"pending", "accepted", "preparing", "cooking", "ready", "delivery", "delivered", "cancelled"}

	for _, status := range validStatuses {
		t.Run(status, func(t *testing.T) {
			orderID := "test-order-" + status
			existingOrder := &models.PizzaOrder{
				ID:     orderID,
				Status: "pending",
			}

			mockOrderRepo.On("UpdateOrderStatus", mock.Anything, orderID, status).Return(nil)
			mockRedisRepo.On("GetActiveOrder", mock.Anything, orderID).Return(existingOrder, nil)
			mockRedisRepo.On("SaveActiveOrder", mock.Anything, mock.MatchedBy(func(order *models.PizzaOrder) bool {
				return order.ID == orderID && order.Status == status
			})).Return(nil)

			err := service.UpdateOrderStatus(context.Background(), orderID, status)
			require.NoError(t, err, "Status %s should be valid", status)
		})
	}
}

// TestOrderService_UpdateOrderStatus_PostgreSQLError тестирует ошибку при обновлении в PostgreSQL
func TestOrderService_UpdateOrderStatus_PostgreSQLError(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	newStatus := "preparing"

	mockOrderRepo.On("UpdateOrderStatus", mock.Anything, orderID, newStatus).Return(errors.New("database error"))

	err := service.UpdateOrderStatus(context.Background(), orderID, newStatus)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to update order status in PostgreSQL")
	mockOrderRepo.AssertExpectations(t)
	mockRedisRepo.AssertNotCalled(t, "GetActiveOrder")
}

// TestOrderService_UpdateOrderStatus_RedisNotFound тестирует случай, когда заказ не найден в Redis
func TestOrderService_UpdateOrderStatus_RedisNotFound(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	newStatus := "preparing"

	mockOrderRepo.On("UpdateOrderStatus", mock.Anything, orderID, newStatus).Return(nil)
	mockRedisRepo.On("GetActiveOrder", mock.Anything, orderID).Return(nil, errors.New("not found"))

	err := service.UpdateOrderStatus(context.Background(), orderID, newStatus)

	require.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
	mockRedisRepo.AssertExpectations(t)
	mockRedisRepo.AssertNotCalled(t, "SaveActiveOrder")
}

// TestOrderService_UpdateOrderStatus_RedisSaveError тестирует ошибку при сохранении в Redis
func TestOrderService_UpdateOrderStatus_RedisSaveError(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	orderID := "test-order-123"
	newStatus := "preparing"
	existingOrder := &models.PizzaOrder{
		ID:     orderID,
		Status: "pending",
	}

	mockOrderRepo.On("UpdateOrderStatus", mock.Anything, orderID, newStatus).Return(nil)
	mockRedisRepo.On("GetActiveOrder", mock.Anything, orderID).Return(existingOrder, nil)
	mockRedisRepo.On("SaveActiveOrder", mock.Anything, mock.Anything).Return(errors.New("redis save error"))

	// Ошибка Redis игнорируется, поэтому не должно быть ошибки
	err := service.UpdateOrderStatus(context.Background(), orderID, newStatus)

	require.NoError(t, err)
	mockOrderRepo.AssertExpectations(t)
	mockRedisRepo.AssertExpectations(t)
}

// TestOrderService_validateOrder_DefaultStatus тестирует установку статуса по умолчанию
func TestOrderService_validateOrder_DefaultStatus(t *testing.T) {
	mockOrderRepo := new(MockOrderRepository)
	mockRedisRepo := new(MockRedisRepository)
	service := NewOrderService(mockOrderRepo, mockRedisRepo)

	order := &models.PizzaOrder{
		ID:         "test-order-123",
		DisplayID:  "ORD-001",
		Items: []models.PizzaItem{
			{PizzaName: "Маргарита", Quantity: 1, Price: 500},
		},
		TotalPrice: 500,
		Status:     "", // Пустой статус
		CreatedAt:  time.Now(),
	}

	mockOrderRepo.On("SaveOrder", mock.Anything, mock.MatchedBy(func(o *models.PizzaOrder) bool {
		return o.Status == "pending"
	})).Return(nil)
	mockRedisRepo.On("SaveActiveOrder", mock.Anything, mock.Anything).Return(nil)

	err := service.CreateOrder(context.Background(), order)

	require.NoError(t, err)
	assert.Equal(t, "pending", order.Status)
	mockOrderRepo.AssertExpectations(t)
}

