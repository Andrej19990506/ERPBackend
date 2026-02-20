package services

import (
	"net/http"
	"time"

	"zephyrvpn/gateway-service/internal/config"
)

// RoutingService - логика роутинга к микросервисам (бизнес-логика)
type RoutingService struct {
	config      *config.Config
	httpClient  *http.Client
}

// NewRoutingService создает новый сервис роутинга
func NewRoutingService(cfg *config.Config) *RoutingService {
	return &RoutingService{
		config: cfg,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// RouteRequest проксирует запрос к целевому сервису
func (s *RoutingService) RouteRequest(req *http.Request, targetURL string, userInfo *UserInfo) (*http.Response, error) {
	// Создаем новый запрос к целевому сервису
	targetReq, err := http.NewRequest(req.Method, targetURL+req.URL.Path, req.Body)
	if err != nil {
		return nil, err
	}

	// Копируем заголовки (кроме Authorization)
	for key, values := range req.Header {
		if key != "Authorization" {
			for _, value := range values {
				targetReq.Header.Add(key, value)
			}
		}
	}

	// Добавляем user context в заголовки (микросервисы получают user info)
	if userInfo != nil {
		targetReq.Header.Set("X-User-ID", userInfo.UserID)
		targetReq.Header.Set("X-User-Role", userInfo.Role)
		if userInfo.StaffRole != "" {
			targetReq.Header.Set("X-User-Staff-Role", userInfo.StaffRole)
		}
		if userInfo.LegalEntityID != "" {
			targetReq.Header.Set("X-Legal-Entity-ID", userInfo.LegalEntityID)
		}
		if userInfo.IsSuperAdmin {
			targetReq.Header.Set("X-Is-Super-Admin", "true")
		}
	}

	// Копируем query параметры
	targetReq.URL.RawQuery = req.URL.RawQuery

	// Выполняем запрос
	return s.httpClient.Do(targetReq)
}


// GetServiceURL возвращает URL целевого сервиса по пути
func (s *RoutingService) GetServiceURL(path string) string {
	// Определяем целевой сервис по пути
	if s.isAuthPath(path) {
		return s.config.AuthServiceHTTP
	}
	if s.isOrderPath(path) {
		return s.config.OrderServiceURL
	}
	if s.isMenuPath(path) {
		return s.config.MenuServiceURL
	}
	if s.isInventoryPath(path) {
		return s.config.InventoryServiceURL
	}
	if s.isFinancePath(path) {
		return s.config.FinanceServiceURL
	}
	if s.isRecipePath(path) {
		return s.config.RecipeServiceURL
	}
	if s.isTechnologistPath(path) {
		return s.config.TechnologistServiceURL
	}

	// По умолчанию - основной сервер (для обратной совместимости)
	return s.config.OrderServiceURL
}

// Вспомогательные методы для определения сервиса по пути
func (s *RoutingService) isAuthPath(path string) bool {
	return len(path) >= 5 && path[:5] == "/auth"
}

func (s *RoutingService) isOrderPath(path string) bool {
	return len(path) >= 6 && (path[:6] == "/order" || path[:4] == "/erp")
}

func (s *RoutingService) isMenuPath(path string) bool {
	return len(path) >= 5 && (path[:5] == "/menu" || path[:8] == "/v1/menu" || path[:9] == "/v1/pizza" || path[:9] == "/v1/extra" || path[:7] == "/v1/set")
}

func (s *RoutingService) isInventoryPath(path string) bool {
	return len(path) >= 10 && path[:10] == "/inventory"
}

func (s *RoutingService) isFinancePath(path string) bool {
	return len(path) >= 8 && path[:8] == "/finance"
}

func (s *RoutingService) isRecipePath(path string) bool {
	return len(path) >= 8 && path[:8] == "/recipes"
}

func (s *RoutingService) isTechnologistPath(path string) bool {
	return len(path) >= 13 && path[:13] == "/technologist"
}

