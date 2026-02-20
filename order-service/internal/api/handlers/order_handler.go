package handlers

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"zephyrvpn/order-service/internal/services"
)

// OrderHandler обрабатывает HTTP запросы для заказов
// Order-service отвечает ТОЛЬКО за создание, хранение и минимальную валидацию заказов
type OrderHandler struct {
	orderService services.OrderService
}

// NewOrderHandler создает новый handler для заказов
func NewOrderHandler(orderService services.OrderService) *OrderHandler {
	return &OrderHandler{
		orderService: orderService,
	}
}

// GetOrder получает заказ по ID
func (h *OrderHandler) GetOrder(c *gin.Context) {
	orderID := c.Param("id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order ID is required"})
		return
	}

	order, err := h.orderService.GetOrder(c.Request.Context(), orderID)
	if err != nil {
		log.Printf("❌ GetOrder: заказ %s не найден: %v", orderID, err)
		c.JSON(http.StatusNotFound, gin.H{"error": "Order not found"})
		return
	}

	c.JSON(http.StatusOK, order)
}

// UpdateOrderStatus обновляет статус заказа
func (h *OrderHandler) UpdateOrderStatus(c *gin.Context) {
	orderID := c.Param("id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order ID is required"})
		return
	}

	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.orderService.UpdateOrderStatus(c.Request.Context(), orderID, req.Status); err != nil {
		log.Printf("❌ UpdateOrderStatus: ошибка обновления статуса заказа %s: %v", orderID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":  true,
		"order_id": orderID,
		"status":   req.Status,
	})
}

// UpdateOrderBranch обновляет branch_id заказа
func (h *OrderHandler) UpdateOrderBranch(c *gin.Context) {
	orderID := c.Param("id")
	if orderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "order ID is required"})
		return
	}

	var req struct {
		BranchID string `json:"branch_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.orderService.UpdateOrderBranch(c.Request.Context(), orderID, req.BranchID); err != nil {
		log.Printf("❌ UpdateOrderBranch: ошибка обновления branch_id заказа %s: %v", orderID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":   true,
		"order_id":  orderID,
		"branch_id": req.BranchID,
	})
}

