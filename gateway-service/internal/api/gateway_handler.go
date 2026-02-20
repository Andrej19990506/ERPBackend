package api

import (
	"bytes"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"zephyrvpn/gateway-service/internal/config"
	"zephyrvpn/gateway-service/internal/services"
)

// GatewayHandler обрабатывает HTTP запросы (только вызовы сервисов)
type GatewayHandler struct {
	authService    *services.AuthService
	routingService *services.RoutingService
	config         *config.Config
}

// NewGatewayHandler создает новый handler
func NewGatewayHandler(authService *services.AuthService, routingService *services.RoutingService, cfg *config.Config) *GatewayHandler {
	return &GatewayHandler{
		authService:    authService,
		routingService: routingService,
		config:         cfg,
	}
}

// ProxyRequest проксирует запрос к целевому микросервису
func (h *GatewayHandler) ProxyRequest(c *gin.Context) {
	// Получаем user info из context (установлен в middleware)
	userInfo, exists := c.Get("user_info")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "User info not found in context",
		})
		return
	}

	// Преобразуем в нужный тип
	info, ok := userInfo.(*services.UserInfo)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Invalid user info type",
		})
		return
	}

	// Определяем целевой сервис
	targetURL := h.routingService.GetServiceURL(c.Request.URL.Path)

	// Создаем новый запрос с телом
	var body io.Reader
	if c.Request.Body != nil {
		bodyBytes, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": "Failed to read request body",
			})
			return
		}
		body = bytes.NewReader(bodyBytes)
		// Восстанавливаем body для возможного повторного чтения
		c.Request.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	}

	// Создаем запрос к целевому сервису
	req, err := http.NewRequest(c.Request.Method, targetURL+c.Request.URL.Path, body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to create request",
		})
		return
	}

	// Копируем заголовки (кроме Authorization)
	for key, values := range c.Request.Header {
		if key != "Authorization" {
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
	}

	// Добавляем user context в заголовки
	req.Header.Set("X-User-ID", info.UserID)
	req.Header.Set("X-User-Role", info.Role)
	if info.StaffRole != "" {
		req.Header.Set("X-User-Staff-Role", info.StaffRole)
	}
	if info.LegalEntityID != "" {
		req.Header.Set("X-Legal-Entity-ID", info.LegalEntityID)
	}
	if info.IsSuperAdmin {
		req.Header.Set("X-Is-Super-Admin", "true")
	}

	// Копируем query параметры
	req.URL.RawQuery = c.Request.URL.RawQuery

	// Выполняем запрос к целевому сервису
	resp, err := h.routingService.RouteRequest(req, targetURL, info)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "Failed to reach target service",
			"details": err.Error(),
		})
		return
	}
	defer resp.Body.Close()

	// Копируем заголовки ответа
	for key, values := range resp.Header {
		for _, value := range values {
			c.Writer.Header().Add(key, value)
		}
	}

	// Устанавливаем статус код
	c.Status(resp.StatusCode)

	// Копируем тело ответа
	io.Copy(c.Writer, resp.Body)
}

