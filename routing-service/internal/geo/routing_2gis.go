package geo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// DGISRoutingClient клиент для работы с 2ГИС Routing API
type DGISRoutingClient struct {
	apiKey  string
	client  *http.Client
	baseURL string
}

// NewDGISRoutingClient создает новый клиент для 2ГИС Routing API
func NewDGISRoutingClient(apiKey string) *DGISRoutingClient {
	if apiKey == "" {
		return nil
	}

	return &DGISRoutingClient{
		apiKey: apiKey,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
		// 2ГИС использует разные endpoints для разных API
		// Для маршрутизации обычно используется routing.api.2gis.com или catalog.api.2gis.com
		baseURL: "https://catalog.api.2gis.com",
	}
}

// RouteResponse ответ от 2ГИС API (упрощенная версия)
// Реальный формат может отличаться в зависимости от конкретного API endpoint
type RouteResponse struct {
	Status string `json:"status"`
	Result struct {
		TotalDistance float64 `json:"total_distance"` // в метрах
		TotalDuration float64 `json:"total_duration"`  // в секундах
	} `json:"result"`
	Error *struct {
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"error"`
}

// GetRouteDistance получает расстояние маршрута по дорогам через 2ГИС API
// Возвращает расстояние в метрах и время в секундах
// Примечание: Точный формат API 2ГИС может отличаться, нужно проверить документацию
func (c *DGISRoutingClient) GetRouteDistance(lat1, lon1, lat2, lon2 float64) (distance float64, duration float64, err error) {
	if c == nil || c.apiKey == "" {
		return 0, 0, fmt.Errorf("2GIS API key not configured")
	}

	// Формируем URL для запроса маршрута
	// Формат может быть разным в зависимости от версии API 2ГИС
	// Пример: /routing/7.0.0/global?point1=lat1,lon1&point2=lat2,lon2&key=API_KEY
	url := fmt.Sprintf("%s/routing/7.0.0/global?point1=%.6f,%.6f&point2=%.6f,%.6f&key=%s&type=auto",
		c.baseURL, lat1, lon1, lat2, lon2, c.apiKey)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", "ZephyrVPN-Routing-Service/1.0")
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, 0, fmt.Errorf("2GIS API returned status %d", resp.StatusCode)
	}

	var routeResp RouteResponse
	if err := json.NewDecoder(resp.Body).Decode(&routeResp); err != nil {
		return 0, 0, fmt.Errorf("failed to decode response: %w", err)
	}

	if routeResp.Error != nil {
		return 0, 0, fmt.Errorf("2GIS API error: %s (code: %d)", routeResp.Error.Message, routeResp.Error.Code)
	}

	if routeResp.Status != "ok" {
		return 0, 0, fmt.Errorf("2GIS API returned status: %s", routeResp.Status)
	}

	// Возвращаем расстояние и время
	distance = routeResp.Result.TotalDistance
	duration = routeResp.Result.TotalDuration

	return distance, duration, nil
}

// CalculateRouteDistanceWithFallback вычисляет расстояние маршрута
// Сначала пробует 2ГИС API (если настроен), затем fallback на Vincenty
func CalculateRouteDistanceWithFallback(
	dgisClient *DGISRoutingClient,
	lat1, lon1, lat2, lon2 float64,
) (distance float64, duration float64, err error) {
	// Если 2ГИС клиент настроен, используем его
	if dgisClient != nil {
		dist, dur, err := dgisClient.GetRouteDistance(lat1, lon1, lat2, lon2)
		if err == nil {
			return dist, dur, nil
		}
		// Если ошибка - используем fallback (логирование в routing_service.go)
	}

	// Fallback на Vincenty (расстояние по прямой)
	distance = CalculateDistance(lat1, lon1, lat2, lon2)
	// Для расстояния по прямой время не вычисляется
	duration = 0

	return distance, duration, nil
}

