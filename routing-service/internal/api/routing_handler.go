package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"zephyrvpn/routing-service/internal/services"
)

// RoutingHandler обрабатывает HTTP запросы для маршрутизации
type RoutingHandler struct {
	routingService *services.RoutingService
}

// NewRoutingHandler создает новый экземпляр RoutingHandler
func NewRoutingHandler(routingService *services.RoutingService) *RoutingHandler {
	return &RoutingHandler{
		routingService: routingService,
	}
}

// FindBranchRequest представляет запрос на поиск филиала
type FindBranchRequest struct {
	Latitude  float64 `json:"latitude" binding:"required"`
	Longitude float64 `json:"longitude" binding:"required"`
	IsPickup  bool    `json:"is_pickup"` // Самовывоз (true) или доставка (false). Dark kitchen не выбирается для самовывоза
}

// FindBranchResponse представляет ответ с найденным филиалом
type FindBranchResponse struct {
	Branch   interface{} `json:"branch"`
	Distance float64     `json:"distance"` // в метрах
}

// FindNearestBranch обрабатывает POST /api/v1/routing/find-branch
func (h *RoutingHandler) FindNearestBranch(c *gin.Context) {
	var req FindBranchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request",
			"details": err.Error(),
		})
		return
	}

	branch, distance, err := h.routingService.FindNearestBranch(c.Request.Context(), req.Latitude, req.Longitude, req.IsPickup)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to find nearest branch",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, FindBranchResponse{
		Branch:   branch,
		Distance: distance,
	})
}

// HealthCheck обрабатывает GET /health
func (h *RoutingHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"service": "routing-service",
		"version": "1.0.0",
	})
}

