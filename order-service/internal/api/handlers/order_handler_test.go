package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zephyrvpn/order-service/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// MockOrderService - мок для OrderService
type MockOrderService struct {
	mock.Mock
}

func (m *MockOrderService) CreateOrder(ctx context.Context, order *models.PizzaOrder) error {
	args := m.Called(ctx, order)
	return args.Error(0)
}

func (m *MockOrderService) SaveOrder(ctx context.Context, order *models.PizzaOrder) error {
	args := m.Called(ctx, order)
	return args.Error(0)
}

func (m *MockOrderService) GetOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.PizzaOrder), args.Error(1)
}

func (m *MockOrderService) UpdateOrderStatus(ctx context.Context, id string, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

// TestOrderHandler_GetOrder_Success тестирует успешное получение заказа
func TestOrderHandler_GetOrder_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderService)
	handler := NewOrderHandler(mockService)

	orderID := "test-order-123"
	expectedOrder := &models.PizzaOrder{
		ID:         orderID,
		DisplayID:  "ORD-001",
		TotalPrice: 500,
		Status:     "pending",
		CreatedAt:  time.Now(),
	}

	mockService.On("GetOrder", mock.Anything, orderID).Return(expectedOrder, nil)

	req, _ := http.NewRequest("GET", "/api/v1/orders/"+orderID, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{gin.Param{Key: "id", Value: orderID}}

	handler.GetOrder(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var response models.PizzaOrder
	err := json.Unmarshal(w.Body.Bytes(), &response)
	require.NoError(t, err)
	assert.Equal(t, expectedOrder.ID, response.ID)
	mockService.AssertExpectations(t)
}

// TestOrderHandler_GetOrder_NotFound тестирует случай, когда заказ не найден
func TestOrderHandler_GetOrder_NotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderService)
	handler := NewOrderHandler(mockService)

	orderID := "non-existent-order"
	mockService.On("GetOrder", mock.Anything, orderID).Return(nil, assert.AnError)

	req, _ := http.NewRequest("GET", "/api/v1/orders/"+orderID, nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{gin.Param{Key: "id", Value: orderID}}

	handler.GetOrder(c)

	assert.Equal(t, http.StatusNotFound, w.Code)
	mockService.AssertExpectations(t)
}

// TestOrderHandler_GetOrder_EmptyID тестирует случай с пустым ID
func TestOrderHandler_GetOrder_EmptyID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderService)
	handler := NewOrderHandler(mockService)

	req, _ := http.NewRequest("GET", "/api/v1/orders/", nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{}

	handler.GetOrder(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	mockService.AssertNotCalled(t, "GetOrder")
}

// TestOrderHandler_UpdateOrderStatus_Success тестирует успешное обновление статуса
func TestOrderHandler_UpdateOrderStatus_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderService)
	handler := NewOrderHandler(mockService)

	orderID := "test-order-123"
	newStatus := "preparing"
	mockService.On("UpdateOrderStatus", mock.Anything, orderID, newStatus).Return(nil)

	reqBody := map[string]string{"status": newStatus}
	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("PUT", "/api/v1/orders/"+orderID+"/status", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{gin.Param{Key: "id", Value: orderID}}

	handler.UpdateOrderStatus(c)

	assert.Equal(t, http.StatusOK, w.Code)
	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	require.NoError(t, err)
	assert.True(t, response["success"].(bool))
	assert.Equal(t, orderID, response["order_id"])
	assert.Equal(t, newStatus, response["status"])
	mockService.AssertExpectations(t)
}

// TestOrderHandler_UpdateOrderStatus_InvalidRequest тестирует невалидный запрос
func TestOrderHandler_UpdateOrderStatus_InvalidRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderService)
	handler := NewOrderHandler(mockService)

	orderID := "test-order-123"
	req, _ := http.NewRequest("PUT", "/api/v1/orders/"+orderID+"/status", bytes.NewBuffer([]byte("invalid json")))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{gin.Param{Key: "id", Value: orderID}}

	handler.UpdateOrderStatus(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	mockService.AssertNotCalled(t, "UpdateOrderStatus")
}

// TestOrderHandler_UpdateOrderStatus_EmptyID тестирует случай с пустым ID
func TestOrderHandler_UpdateOrderStatus_EmptyID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderService)
	handler := NewOrderHandler(mockService)

	reqBody := map[string]string{"status": "preparing"}
	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("PUT", "/api/v1/orders//status", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{}

	handler.UpdateOrderStatus(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	mockService.AssertNotCalled(t, "UpdateOrderStatus")
}

// TestOrderHandler_NewOrderHandler тестирует создание нового handler
func TestOrderHandler_NewOrderHandler(t *testing.T) {
	mockService := new(MockOrderService)
	handler := NewOrderHandler(mockService)

	require.NotNil(t, handler)
	assert.Equal(t, mockService, handler.orderService)
}

// TestOrderHandler_UpdateOrderStatus_ServiceError тестирует ошибку сервиса при обновлении статуса
func TestOrderHandler_UpdateOrderStatus_ServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mockService := new(MockOrderService)
	handler := NewOrderHandler(mockService)

	orderID := "test-order-123"
	newStatus := "preparing"
	mockService.On("UpdateOrderStatus", mock.Anything, orderID, newStatus).Return(assert.AnError)

	reqBody := map[string]string{"status": newStatus}
	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("PUT", "/api/v1/orders/"+orderID+"/status", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{gin.Param{Key: "id", Value: orderID}}

	handler.UpdateOrderStatus(c)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	var response map[string]interface{}
	err := json.Unmarshal(w.Body.Bytes(), &response)
	require.NoError(t, err)
	assert.Contains(t, response["error"].(string), "error")
	mockService.AssertExpectations(t)
}

