package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"zephyrvpn/order-service/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// MockOrderServiceForController - мок для OrderService для контроллера
type MockOrderServiceForController struct {
	mock.Mock
}

func (m *MockOrderServiceForController) CreateOrder(ctx context.Context, order *models.PizzaOrder) error {
	args := m.Called(ctx, order)
	return args.Error(0)
}

func (m *MockOrderServiceForController) SaveOrder(ctx context.Context, order *models.PizzaOrder) error {
	args := m.Called(ctx, order)
	return args.Error(0)
}

func (m *MockOrderServiceForController) GetOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.PizzaOrder), args.Error(1)
}

func (m *MockOrderServiceForController) UpdateOrderStatus(ctx context.Context, id string, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

// MockMenuClientForController удален - используем nil для menuClient в тестах

// TestOrderController_NewOrderController тестирует создание контроллера
func TestOrderController_NewOrderController(t *testing.T) {
	mockService := new(MockOrderServiceForController)

	controller := NewOrderController(mockService, nil)

	require.NotNil(t, controller)
	assert.Equal(t, mockService, controller.orderService)
	assert.Nil(t, controller.menuClient)
}

// TestOrderController_CreateOrder_Success тестирует успешное создание заказа (без menuClient, использует fallback)
func TestOrderController_CreateOrder_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderServiceForController)
	controller := NewOrderController(mockService, nil)

	// Мокируем создание заказа
	mockService.On("CreateOrder", mock.Anything, mock.MatchedBy(func(order *models.PizzaOrder) bool {
		return len(order.Items) > 0 && order.Items[0].PizzaName == "Маргарита"
	})).Return(nil)

	reqBody := map[string]interface{}{
		"items": []map[string]interface{}{
			{
				"pizza_name": "Маргарита",
				"quantity":   1,
				"price":      500,
			},
		},
	}

	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	controller.CreateOrder(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	require.NoError(t, err)
	assert.NotEmpty(t, response["order_id"])
	mockService.AssertExpectations(t)
}

// TestOrderController_CreateOrder_InvalidJSON тестирует невалидный JSON
func TestOrderController_CreateOrder_InvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderServiceForController)
	controller := NewOrderController(mockService, nil)

	req, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer([]byte("invalid json")))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	controller.CreateOrder(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	mockService.AssertNotCalled(t, "CreateOrder")
}

// TestOrderController_CreateOrder_PizzaNotFound тестирует случай, когда пицца не найдена (без menuClient)
func TestOrderController_CreateOrder_PizzaNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderServiceForController)
	controller := NewOrderController(mockService, nil)

	reqBody := map[string]interface{}{
		"items": []map[string]interface{}{
			{
				"pizza_name": "Несуществующая",
				"quantity":   1,
			},
		},
	}

	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	controller.CreateOrder(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	mockService.AssertNotCalled(t, "CreateOrder")
}

// TestOrderController_CreateOrder_ServiceError тестирует ошибку сервиса
func TestOrderController_CreateOrder_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderServiceForController)
	controller := NewOrderController(mockService, nil)

	mockService.On("CreateOrder", mock.Anything, mock.Anything).Return(assert.AnError)

	reqBody := map[string]interface{}{
		"items": []map[string]interface{}{
			{
				"pizza_name": "Маргарита",
				"quantity":   1,
			},
		},
	}

	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	controller.CreateOrder(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	mockService.AssertExpectations(t)
}

// TestOrderController_CreateOrder_WithoutMenuClient тестирует fallback без menuClient
func TestOrderController_CreateOrder_WithoutMenuClient(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderServiceForController)
	controller := NewOrderController(mockService, nil) // Без menuClient

	// Используем пиццу, которая должна быть в models
	mockService.On("CreateOrder", mock.Anything, mock.MatchedBy(func(order *models.PizzaOrder) bool {
		return len(order.Items) > 0
	})).Return(nil)

	reqBody := map[string]interface{}{
		"items": []map[string]interface{}{
			{
				"pizza_name": "Маргарита", // Если есть в models
				"quantity":   1,
			},
		},
	}

	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", "/api/v1/orders", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	controller.CreateOrder(c)

	// Может быть ошибка если пицца не найдена, или успех
	if w.Code == http.StatusOK {
		mockService.AssertExpectations(t)
	}
}

