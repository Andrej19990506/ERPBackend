package api

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"zephyrvpn/gateway-service/internal/config"
	"zephyrvpn/gateway-service/internal/middleware"
	"zephyrvpn/gateway-service/internal/services"
)

// RegisterRoutes регистрирует все роуты
func RegisterRoutes(r *gin.Engine, authService *services.AuthService, routingService *services.RoutingService, cfg *config.Config) {
	handler := NewGatewayHandler(authService, routingService, cfg)

	// Публичные роуты (не требуют авторизации)
	public := r.Group("")
	{
		public.GET("/health", func(c *gin.Context) {
			c.JSON(200, gin.H{
				"status":  "ok",
				"service": "gateway-service",
				"version": "1.0.0",
			})
		})
	}

	// Auth роуты - проксируем напрямую в auth-service (регистрируем первыми)
	authGroup := r.Group("/api/v1/auth")
	authGroup.Any("/*path", handler.ProxyToAuthService)

	// Защищенные роуты - используем NoRoute на уровне движка для обработки всех необработанных путей
	// Это позволяет избежать конфликта с catch-all маршрутом
	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		
		// Пропускаем уже обработанные пути
		if path == "/health" {
			c.Next()
			return
		}
		
		// Auth пути уже обработаны выше
		if len(path) >= 11 && path[:11] == "/api/v1/auth" {
			c.Next()
			return
		}
		
		// Для всех /api/v1/* путей (кроме /auth) применяем авторизацию и проксируем
		if len(path) >= 8 && path[:8] == "/api/v1/" {
			// Применяем middleware авторизации
			middleware.AuthMiddleware(authService)(c)
			if c.IsAborted() {
				return
			}
			handler.ProxyRequest(c)
			return
		}
		
		// Для всех остальных путей возвращаем 404
		c.JSON(404, gin.H{"error": "Not found"})
	})
}

// ProxyToAuthService проксирует запросы к auth-service (для login/refresh)
func (h *GatewayHandler) ProxyToAuthService(c *gin.Context) {
	// Проксируем напрямую в auth-service без проверки токена
	targetURL := h.config.AuthServiceHTTP
	// Используем полный путь запроса для проксирования
	// Например: /api/v1/auth/super-admin/login -> проксируем как есть в auth-service
	path := c.Request.URL.Path
	if path == "" {
		path = "/"
	}

	// Создаем полный URL для проксирования
	fullURL := targetURL + path
	// Создаем запрос к auth-service
	req, err := http.NewRequest(c.Request.Method, fullURL, c.Request.Body)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to create request"})
		return
	}

	// Копируем заголовки
	for key, values := range c.Request.Header {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	// Копируем query параметры
	req.URL.RawQuery = c.Request.URL.RawQuery

	// Выполняем запрос
	resp, err := h.routingService.RouteRequest(req, targetURL, nil)
	if err != nil {
		c.JSON(502, gin.H{"error": "Failed to reach auth service"})
		return
	}
	defer resp.Body.Close()

	// Копируем ответ
	for key, values := range resp.Header {
		for _, value := range values {
			c.Writer.Header().Add(key, value)
		}
	}
	c.Status(resp.StatusCode)
	io.Copy(c.Writer, resp.Body)
}

