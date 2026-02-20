package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"zephyrvpn/routing-service/internal/geo"
	"zephyrvpn/routing-service/internal/models"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// RoutingService управляет маршрутизацией заказов на филиалы
type RoutingService struct {
	db         *gorm.DB
	redis      *redis.Client
	cacheTTL   time.Duration
	dgisClient *geo.DGISRoutingClient // Клиент для 2ГИС Routing API
}

// NewRoutingService создает новый экземпляр RoutingService
func NewRoutingService(db *gorm.DB, redisClient *redis.Client, cacheTTLSeconds int, dgisAPIKey string) *RoutingService {
	return &RoutingService{
		db:         db,
		redis:      redisClient,
		cacheTTL:   time.Duration(cacheTTLSeconds) * time.Second,
		dgisClient: geo.NewDGISRoutingClient(dgisAPIKey),
	}
}

// FindNearestBranch находит ближайший активный филиал к указанным координатам
// Использует кэширование для оптимизации производительности
// 
// Логика по типам филиалов:
// - dine_in: поддерживает доставку, самовывоз и в зале (все три варианта)
// - delivery_only: только доставка
// - dark_kitchen: только доставка (без приема гостей)
// - pickup_only: только самовывоз (без доставки и без зала)
//
// isPickup: 
//   - true: самовывоз или в зале (dine_in и pickup_only филиалы)
//   - false: доставка (dine_in, delivery_only, dark_kitchen филиалы)
func (rs *RoutingService) FindNearestBranch(ctx context.Context, latitude, longitude float64, isPickup bool) (*models.Branch, float64, error) {
	// Валидация координат
	if !geo.IsValidCoordinate(latitude, longitude) {
		return nil, 0, fmt.Errorf("invalid coordinates: lat=%.6f, lon=%.6f", latitude, longitude)
	}

	// Проверяем кэш (ключ включает isPickup для разделения кэша самовывоза и доставки)
	cacheKey := rs.getCacheKey(latitude, longitude, isPickup)
	if cached, err := rs.getFromCache(ctx, cacheKey); err == nil && cached != nil {
		log.Printf("✅ Cache hit for coordinates: lat=%.6f, lon=%.6f, isPickup=%v", latitude, longitude, isPickup)
		return cached.Branch, cached.Distance, nil
	}

	// Получаем все активные филиалы с координатами
	// Логика по типам филиалов:
	// - dine_in: поддерживает доставку, самовывоз и в зале
	// - delivery_only: только доставка
	// - dark_kitchen: только доставка (без приема гостей)
	// - pickup_only: только самовывоз (без доставки и без зала)
	query := rs.db.WithContext(ctx).
		Where("is_active = ? AND latitude IS NOT NULL AND longitude IS NOT NULL AND deleted_at IS NULL", true)
	
	if isPickup {
		// Для самовывоза подходят dine_in (с залом) и pickup_only (только самовывоз) филиалы
		query = query.Where("branch_type IN ?", []string{"dine_in", "pickup_only"})
		log.Printf("🔍 Поиск филиала для самовывоза (dine_in и pickup_only филиалы)")
	} else {
		// Для доставки подходят: dine_in, delivery_only, dark_kitchen (исключаем pickup_only)
		query = query.Where("branch_type IN ?", []string{"dine_in", "delivery_only", "dark_kitchen"})
		log.Printf("🔍 Поиск филиала для доставки (dine_in, delivery_only, dark_kitchen)")
	}
	
	var branches []models.Branch
	if err := query.Find(&branches).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to fetch branches: %w", err)
	}

	if len(branches) == 0 {
		return nil, 0, fmt.Errorf("no active branches with coordinates found")
	}

	log.Printf("🔍 Найдено %d активных филиалов с координатами. Проверяем расстояния от точки (%.6f, %.6f)...", 
		len(branches), latitude, longitude)

	// Находим ближайший филиал
	var nearestBranch *models.Branch
	var minDistance float64 = -1
	branchDistances := make([]struct {
		branch   *models.Branch
		distance float64
		method   string
	}, 0, len(branches))

	for i := range branches {
		if !branches[i].HasValidCoordinates() {
			log.Printf("⚠️ Филиал %s (ID: %s) пропущен: невалидные координаты", 
				branches[i].Name, branches[i].ID)
			continue
		}

		// Используем 2ГИС API для реального маршрута по дорогам (если настроен)
		// Fallback на Vincenty (расстояние по прямой)
		distance, duration, err := geo.CalculateRouteDistanceWithFallback(
			rs.dgisClient,
			latitude, longitude,
			*branches[i].Latitude, *branches[i].Longitude,
		)
		method := "2ГИС API (по дорогам)"
		if err != nil {
			// Если ошибка с 2ГИС, используем Vincenty
			distance = geo.CalculateDistance(
				latitude, longitude,
				*branches[i].Latitude, *branches[i].Longitude,
			)
			method = "Vincenty (по прямой)"
		}

		// Логируем расстояние до каждого филиала
		if duration > 0 {
			log.Printf("  📍 Филиал: %s (ID: %s, адрес: %s, город: %s) - расстояние: %.2f м (%.2f км), время: %.0f сек, метод: %s", 
				branches[i].Name, branches[i].ID, branches[i].Address, branches[i].City, 
				distance, distance/1000, duration, method)
		} else {
			log.Printf("  📍 Филиал: %s (ID: %s, адрес: %s, город: %s) - расстояние: %.2f м (%.2f км), метод: %s", 
				branches[i].Name, branches[i].ID, branches[i].Address, branches[i].City, 
				distance, distance/1000, method)
		}

		branchDistances = append(branchDistances, struct {
			branch   *models.Branch
			distance float64
			method   string
		}{
			branch:   &branches[i],
			distance: distance,
			method:   method,
		})

		if minDistance < 0 || distance < minDistance {
			minDistance = distance
			nearestBranch = &branches[i]
		}
	}

	if nearestBranch == nil {
		return nil, 0, fmt.Errorf("no valid branches found")
	}

	// Логируем итоговый выбор
	log.Printf("✅ Выбран ближайший филиал: %s (ID: %s)", nearestBranch.Name, nearestBranch.ID)
	log.Printf("   📏 Расстояние: %.2f м (%.2f км)", minDistance, minDistance/1000)
	
	// Логируем все остальные филиалы для сравнения
	if len(branchDistances) > 1 {
		log.Printf("   📊 Сравнение с другими филиалами:")
		for _, bd := range branchDistances {
			if bd.branch.ID != nearestBranch.ID {
				diff := bd.distance - minDistance
				log.Printf("      - %s: %.2f м (на %.2f м дальше)", bd.branch.Name, bd.distance, diff)
			}
		}
	}

	// Сохраняем в кэш
	rs.saveToCache(ctx, cacheKey, nearestBranch, minDistance)

	log.Printf("📍 Found nearest branch: %s (ID: %s) at distance %.2f meters", 
		nearestBranch.Name, nearestBranch.ID, minDistance)

	return nearestBranch, minDistance, nil
}

// cacheEntry представляет запись в кэше
type cacheEntry struct {
	Branch   *models.Branch `json:"branch"`
	Distance float64        `json:"distance"`
}

// getCacheKey генерирует ключ кэша на основе координат (округленных для группировки) и типа заказа
func (rs *RoutingService) getCacheKey(lat, lon float64, isPickup bool) string {
	// Округляем до 4 знаков после запятой (~11 метров точности)
	// Это позволяет кэшировать результаты для близких координат
	latRounded := fmt.Sprintf("%.4f", lat)
	lonRounded := fmt.Sprintf("%.4f", lon)
	pickupSuffix := "delivery"
	if isPickup {
		pickupSuffix = "pickup"
	}
	return fmt.Sprintf("routing:branch:%s:%s:%s", pickupSuffix, latRounded, lonRounded)
}

// getFromCache получает результат из кэша
func (rs *RoutingService) getFromCache(ctx context.Context, key string) (*cacheEntry, error) {
	if rs.redis == nil {
		return nil, fmt.Errorf("redis not available")
	}

	val, err := rs.redis.Get(ctx, key).Result()
	if err == redis.Nil {
		return nil, nil // Кэш не найден - это нормально
	}
	if err != nil {
		return nil, fmt.Errorf("redis get error: %w", err)
	}

	var entry cacheEntry
	if err := json.Unmarshal([]byte(val), &entry); err != nil {
		return nil, fmt.Errorf("cache unmarshal error: %w", err)
	}

	return &entry, nil
}

// saveToCache сохраняет результат в кэш
func (rs *RoutingService) saveToCache(ctx context.Context, key string, branch *models.Branch, distance float64) {
	if rs.redis == nil {
		return // Redis недоступен - пропускаем кэширование
	}

	entry := cacheEntry{
		Branch:   branch,
		Distance: distance,
	}

	data, err := json.Marshal(entry)
	if err != nil {
		log.Printf("⚠️ Failed to marshal cache entry: %v", err)
		return
	}

	if err := rs.redis.Set(ctx, key, data, rs.cacheTTL).Err(); err != nil {
		log.Printf("⚠️ Failed to save to cache: %v", err)
	}
}

// ClearCache очищает кэш маршрутизации (для тестирования или при обновлении филиалов)
func (rs *RoutingService) ClearCache(ctx context.Context) error {
	if rs.redis == nil {
		return nil
	}

	keys, err := rs.redis.Keys(ctx, "routing:branch:*").Result()
	if err != nil {
		return fmt.Errorf("failed to get cache keys: %w", err)
	}

	if len(keys) > 0 {
		if err := rs.redis.Del(ctx, keys...).Err(); err != nil {
			return fmt.Errorf("failed to delete cache keys: %w", err)
		}
		log.Printf("🗑️ Cleared %d cache entries", len(keys))
	}

	return nil
}

