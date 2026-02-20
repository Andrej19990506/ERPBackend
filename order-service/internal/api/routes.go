package api

import (
	"github.com/gin-gonic/gin"
	"zephyrvpn/order-service/internal/api/handlers"
	"zephyrvpn/order-service/internal/clients"
	"zephyrvpn/order-service/internal/services"
)

// RegisterRoutes регистрирует все HTTP роуты для order-service
// Order-service отвечает ТОЛЬКО за создание, хранение и минимальную валидацию заказов
func RegisterRoutes(
	r *gin.Engine,
	orderService services.OrderService,
	menuClient *clients.MenuClient, // gRPC клиент для получения меню
) {
	// Создаем handler с dependency injection
	orderHandler := handlers.NewOrderHandler(orderService)
	orderController := NewOrderController(orderService, menuClient)

	// API роуты для заказов
	apiGroup := r.Group("/api/v1/orders")
	{
		// Создание заказа (HTTP для внешних интеграций, основное - через gRPC)
		apiGroup.POST("/", orderController.CreateOrder)

		// Получение заказа
		apiGroup.GET("/:id", orderHandler.GetOrder)

		// Обновление статуса заказа
		apiGroup.PUT("/:id/status", orderHandler.UpdateOrderStatus)
		
		// Обновление branch_id заказа (для routing-service)
		apiGroup.PATCH("/:id/branch", orderHandler.UpdateOrderBranch)
	}

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"service": "order-service",
			"version": "1.0.0",
		})
	})
}

