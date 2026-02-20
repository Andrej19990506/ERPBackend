package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
	"google.golang.org/protobuf/proto"
	"zephyrvpn/routing-service/internal/services"
	"zephyrvpn/routing-service/internal/pb"
)

// OrderRoutingConsumer обрабатывает заказы из Kafka и определяет филиал
type OrderRoutingConsumer struct {
	reader          *kafka.Reader
	routingService  *services.RoutingService
	orderServiceURL string // URL для обновления заказа
	dgisAPIKey      string // API ключ для 2ГИС (геокодирование)
}

// NewOrderRoutingConsumer создает новый consumer
func NewOrderRoutingConsumer(
	brokers []string,
	groupID string,
	topic string,
	routingService *services.RoutingService,
	orderServiceURL string,
	dgisAPIKey string,
) *OrderRoutingConsumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		GroupID:        groupID,
		Topic:          topic,
		MinBytes:       10e3, // 10KB
		MaxBytes:       10e6, // 10MB
		CommitInterval: time.Second,
		StartOffset:    kafka.LastOffset,
	})

	return &OrderRoutingConsumer{
		reader:          reader,
		routingService: routingService,
		orderServiceURL: orderServiceURL,
		dgisAPIKey:      dgisAPIKey,
	}
}

// Start запускает consumer в отдельной горутине
func (c *OrderRoutingConsumer) Start(ctx context.Context) {
	log.Println("🚀 Starting Kafka consumer for order routing...")

	for {
		select {
		case <-ctx.Done():
			log.Println("🛑 Stopping Kafka consumer...")
			return
		default:
			// Читаем сообщение с таймаутом
			msgCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			msg, err := c.reader.FetchMessage(msgCtx)
			cancel()

			if err != nil {
				if err == context.DeadlineExceeded || err == context.Canceled {
					continue
				}
				log.Printf("⚠️ Error reading Kafka message: %v", err)
				time.Sleep(1 * time.Second)
				continue
			}

			// Обрабатываем сообщение
			if err := c.processMessage(ctx, msg); err != nil {
				log.Printf("❌ Error processing message: %v", err)
				// Не коммитим сообщение при ошибке - оно будет обработано снова
				continue
			}

			// Коммитим сообщение после успешной обработки
			if err := c.reader.CommitMessages(ctx, msg); err != nil {
				log.Printf("⚠️ Error committing message: %v", err)
			}
		}
	}
}

// processMessage обрабатывает одно сообщение из Kafka
func (c *OrderRoutingConsumer) processMessage(ctx context.Context, msg kafka.Message) error {
	// Декодируем protobuf сообщение
	var pbOrder pb.PizzaOrder
	if err := proto.Unmarshal(msg.Value, &pbOrder); err != nil {
		return fmt.Errorf("failed to unmarshal protobuf: %w", err)
	}

	log.Printf("📦 Processing order: %s (display: %s)", pbOrder.Id, pbOrder.DisplayId)

	// Проверяем, есть ли уже branch_id
	if pbOrder.BranchId != "" {
		log.Printf("ℹ️ Order %s already has branch_id: %s", pbOrder.Id, pbOrder.BranchId)
		return nil
	}

	// Проверяем, есть ли координаты в сообщении
	var latitude, longitude float64
	var err error

	// Если есть координаты в сообщении - используем их
	if pbOrder.CustomerLatitude != 0 && pbOrder.CustomerLongitude != 0 {
		latitude = pbOrder.CustomerLatitude
		longitude = pbOrder.CustomerLongitude
		log.Printf("📍 Using coordinates from order: lat=%.6f, lon=%.6f", latitude, longitude)
	} else if pbOrder.DeliveryAddress != "" {
		// Если нет координат, но есть адрес - геокодируем
		// Сначала пробуем 2ГИС, затем fallback на Nominatim
		latitude, longitude, err = c.geocodeAddress(pbOrder.DeliveryAddress)
		if err != nil {
			log.Printf("⚠️ Failed to geocode address '%s' for order %s: %v", 
				pbOrder.DeliveryAddress, pbOrder.Id, err)
			return fmt.Errorf("geocoding failed: %w", err)
		}
		log.Printf("📍 Geocoded address '%s' to: lat=%.6f, lon=%.6f", 
			pbOrder.DeliveryAddress, latitude, longitude)
	} else if pbOrder.IsPickup {
		// Для самовывоза можно использовать pickup_location_id
		log.Printf("ℹ️ Order %s is pickup, skipping routing", pbOrder.Id)
		return nil
	} else {
		// Если нет координат и адреса - пропускаем
		log.Printf("⚠️ Order %s has no delivery address or coordinates, skipping", pbOrder.Id)
		return nil
	}

	// Находим ближайший филиал
	// Передаем is_pickup для исключения dark_kitchen при самовывозе
	branch, distance, err := c.routingService.FindNearestBranch(ctx, latitude, longitude, pbOrder.IsPickup)
	if err != nil {
		log.Printf("❌ Failed to find nearest branch for order %s: %v", pbOrder.Id, err)
		return fmt.Errorf("routing failed: %w", err)
	}

	log.Printf("✅ Found branch %s (distance: %.2f m) for order %s", 
		branch.Name, distance, pbOrder.Id)

	// Обновляем заказ с branch_id
	if err := c.updateOrderBranch(ctx, pbOrder.Id, branch.ID); err != nil {
		log.Printf("❌ Failed to update order %s with branch_id: %v", pbOrder.Id, err)
		return fmt.Errorf("update order failed: %w", err)
	}

	log.Printf("✅ Order %s routed to branch %s", pbOrder.Id, branch.ID)
	return nil
}

// updateOrderBranch обновляет заказ с branch_id через API order-service
func (c *OrderRoutingConsumer) updateOrderBranch(ctx context.Context, orderID, branchID string) error {
	if c.orderServiceURL == "" {
		// Если URL не указан, логируем и продолжаем
		log.Printf("⚠️ OrderServiceURL not set, cannot update order %s", orderID)
		return nil
	}

	// Создаем запрос на обновление
	updateReq := map[string]interface{}{
		"branch_id": branchID,
	}

	reqBody, err := json.Marshal(updateReq)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	// Отправляем PATCH запрос
	url := fmt.Sprintf("%s/api/v1/orders/%s/branch", c.orderServiceURL, orderID)
	
	req, err := http.NewRequestWithContext(ctx, "PATCH", url, strings.NewReader(string(reqBody)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("order service returned status %d", resp.StatusCode)
	}

	log.Printf("✅ Updated order %s with branch_id: %s", orderID, branchID)
	return nil
}

// geocodeAddress геокодирует адрес в координаты
// Сначала пробует 2ГИС API (если ключ настроен), затем fallback на Nominatim
func (c *OrderRoutingConsumer) geocodeAddress(address string) (float64, float64, error) {
	// Если есть ключ 2ГИС, используем его API
	if c.dgisAPIKey != "" {
		lat, lon, err := c.geocodeWith2GIS(address)
		if err == nil {
			log.Printf("✅ Geocoded via 2ГИС: %s -> lat=%.6f, lon=%.6f", address, lat, lon)
			return lat, lon, nil
		}
		log.Printf("⚠️ 2ГИС geocoding failed, trying Nominatim: %v", err)
	}

	// Fallback на Nominatim API (OpenStreetMap)
	return c.geocodeWithNominatim(address)
}

// geocodeWith2GIS геокодирует адрес через 2ГИС API
func (c *OrderRoutingConsumer) geocodeWith2GIS(address string) (float64, float64, error) {
	// 2ГИС Geocoding API
	// Формат: https://catalog.api.2gis.com/3.0/items/geocode?q=ADDRESS&key=API_KEY
	// Правильно кодируем адрес в URL
	encodedAddress := url.QueryEscape(address)
	apiURL := fmt.Sprintf("https://catalog.api.2gis.com/3.0/items/geocode?q=%s&key=%s&fields=items.point",
		encodedAddress, c.dgisAPIKey)

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", "ZephyrVPN-Routing-Service/1.0")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Читаем тело ответа для диагностики
		bodyBytes := make([]byte, 1024)
		n, _ := resp.Body.Read(bodyBytes)
		log.Printf("⚠️ 2ГИС API error response: %s", string(bodyBytes[:n]))
		return 0, 0, fmt.Errorf("2ГИС API returned status %d", resp.StatusCode)
	}

	// Парсим ответ 2ГИС
	var dgisResponse struct {
		Result struct {
			Items []struct {
				Point struct {
					Lat float64 `json:"lat"`
					Lon float64 `json:"lon"`
				} `json:"point"`
			} `json:"items"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
		} `json:"error"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&dgisResponse); err != nil {
		return 0, 0, fmt.Errorf("failed to decode 2ГИС response: %w", err)
	}

	if dgisResponse.Error != nil {
		return 0, 0, fmt.Errorf("2ГИС API error: %s (code: %d)", dgisResponse.Error.Message, dgisResponse.Error.Code)
	}

	if len(dgisResponse.Result.Items) == 0 {
		return 0, 0, fmt.Errorf("no results found in 2ГИС for address: %s", address)
	}

	point := dgisResponse.Result.Items[0].Point
	return point.Lat, point.Lon, nil
}

// geocodeWithNominatim геокодирует адрес через Nominatim API (OpenStreetMap)
func (c *OrderRoutingConsumer) geocodeWithNominatim(address string) (float64, float64, error) {
	// Правильно кодируем адрес в URL
	encodedAddress := url.QueryEscape(address)
	apiURL := fmt.Sprintf("https://nominatim.openstreetmap.org/search?format=json&q=%s&limit=1&accept-language=ru",
		encodedAddress)

	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", "ZephyrVPN-Routing-Service/1.0")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Читаем тело ответа для диагностики
		bodyBytes := make([]byte, 1024)
		n, _ := resp.Body.Read(bodyBytes)
		log.Printf("⚠️ Nominatim API error response: %s", string(bodyBytes[:n]))
		return 0, 0, fmt.Errorf("Nominatim API returned status %d", resp.StatusCode)
	}

	var results []struct {
		Lat string `json:"lat"`
		Lon string `json:"lon"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return 0, 0, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(results) == 0 {
		return 0, 0, fmt.Errorf("no results found for address: %s", address)
	}

	lat, err := strconv.ParseFloat(results[0].Lat, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to parse latitude: %w", err)
	}

	lon, err := strconv.ParseFloat(results[0].Lon, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to parse longitude: %w", err)
	}

	return lat, lon, nil
}

// Close закрывает consumer
func (c *OrderRoutingConsumer) Close() error {
	return c.reader.Close()
}

