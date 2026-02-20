package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
	"zephyrvpn/order-service/internal/models"
	"zephyrvpn/order-service/internal/utils"
)

// serializeItemsToJSONB сериализует []PizzaItem в JSONB для PostgreSQL
func serializeItemsToJSONB(items []models.PizzaItem) interface{} {
	// GORM автоматически конвертирует []byte в JSONB
	jsonData, err := json.Marshal(items)
	if err != nil {
		// В случае ошибки возвращаем пустой массив
		return []byte("[]")
	}
	return jsonData
}

// OrderRepositoryImpl реализация OrderRepository для PostgreSQL
type OrderRepositoryImpl struct {
	db *gorm.DB // Конкретный тип для работы с GORM
}

// NewOrderRepository создает новую реализацию OrderRepository
func NewOrderRepository(db *gorm.DB) OrderRepository {
	return &OrderRepositoryImpl{db: db}
}

func (r *OrderRepositoryImpl) SaveOrder(ctx context.Context, order *models.PizzaOrder) error {
	if r.db == nil {
		return fmt.Errorf("database not available")
	}

	// Конвертируем PizzaOrder в структуру для сохранения в БД
	// Таблица orders партиционирована по месяцам, GORM автоматически определит нужную партицию
	dbOrder := map[string]interface{}{
		"id":                order.ID,
		"display_id":         order.DisplayID,
		"customer_id":       order.CustomerID,
		"customer_first_name": order.CustomerFirstName,
		"customer_last_name":  order.CustomerLastName,
		"customer_phone":      order.CustomerPhone,
		"delivery_address":    order.DeliveryAddress,
		"payment_method":      order.PaymentMethod,
		"is_pickup":           order.IsPickup,
		"call_before_minutes": order.CallBeforeMinutes,
		"items":               serializeItemsToJSONB(order.Items), // Сериализуем Items в JSONB
		"is_set":              order.IsSet,
		"set_name":            order.SetName,
		"total_price":         order.TotalPrice,
		"discount_amount":     order.DiscountAmount,
		"discount_percent":    order.DiscountPercent,
		"final_price":         order.FinalPrice,
		"status":              order.Status,
		"created_at":          order.CreatedAt,
		"updated_at":          time.Now(),
	}

	// UUID поля: конвертируем пустые строки в NULL
	// pickup_location_id только для самовывоза (когда клиент сам выбирает филиал)
	if order.PickupLocationID != "" {
		dbOrder["pickup_location_id"] = order.PickupLocationID
	} else {
		dbOrder["pickup_location_id"] = nil
	}
	
	// branch_id устанавливается routing-service через UpdateOrderBranch, не при создании
	// Всегда NULL при создании, будет установлен позже
	dbOrder["branch_id"] = nil

	// Если есть поля для слотов, добавляем их, иначе NULL
	if order.TargetSlotID != "" {
		dbOrder["target_slot_id"] = order.TargetSlotID
	} else {
		dbOrder["target_slot_id"] = nil
	}
	if !order.VisibleAt.IsZero() {
		dbOrder["visible_at"] = order.VisibleAt
	} else {
		dbOrder["visible_at"] = nil
	}
	if !order.TargetSlotStartTime.IsZero() {
		dbOrder["target_slot_start_time"] = order.TargetSlotStartTime
	} else {
		dbOrder["target_slot_start_time"] = nil
	}

	// Используем прямой SQL запрос для сохранения в партиционированную таблицу
	// GORM автоматически определит нужную партицию на основе created_at
	// Используем Exec вместо Create, чтобы избежать проблемы с LastInsertId
	sql := `INSERT INTO orders (
		id, display_id, customer_id, customer_first_name, customer_last_name, 
		customer_phone, delivery_address, payment_method, is_pickup, pickup_location_id,
		call_before_minutes, items, is_set, set_name, total_price, discount_amount,
		discount_percent, final_price, status, branch_id, created_at, updated_at,
		target_slot_id, target_slot_start_time, visible_at
	) VALUES (
		$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25
	)`
	
	result := r.db.WithContext(ctx).Exec(sql,
		dbOrder["id"],
		dbOrder["display_id"],
		dbOrder["customer_id"],
		dbOrder["customer_first_name"],
		dbOrder["customer_last_name"],
		dbOrder["customer_phone"],
		dbOrder["delivery_address"],
		dbOrder["payment_method"],
		dbOrder["is_pickup"],
		dbOrder["pickup_location_id"],
		dbOrder["call_before_minutes"],
		dbOrder["items"],
		dbOrder["is_set"],
		dbOrder["set_name"],
		dbOrder["total_price"],
		dbOrder["discount_amount"],
		dbOrder["discount_percent"],
		dbOrder["final_price"],
		dbOrder["status"],
		dbOrder["branch_id"],
		dbOrder["created_at"],
		dbOrder["updated_at"],
		dbOrder["target_slot_id"],
		dbOrder["target_slot_start_time"],
		dbOrder["visible_at"],
	)
	
	if result.Error != nil {
		return fmt.Errorf("failed to save order to PostgreSQL: %w", result.Error)
	}

	return nil
}

func (r *OrderRepositoryImpl) GetOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	// TODO: Реализация получения из PostgreSQL
	return nil, fmt.Errorf("not implemented yet")
}

func (r *OrderRepositoryImpl) GetOrdersByStatus(ctx context.Context, status string) ([]*models.PizzaOrder, error) {
	// TODO: Реализация получения по статусу
	return nil, fmt.Errorf("not implemented yet")
}

// GetActiveOrders получает все активные заказы (для BootstrapState)
// Статусы: pending, preparing, cooking, ready, delivery
func (r *OrderRepositoryImpl) GetActiveOrders(ctx context.Context) ([]*models.PizzaOrder, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database not available")
	}

	var orders []*models.PizzaOrder
	
	// Используем GORM для запроса активных заказов
	err := r.db.WithContext(ctx).
		Where("status IN ?", []string{"pending", "preparing", "cooking", "ready", "delivery"}).
		Order("created_at DESC").
		Limit(10000).
		Find(&orders).Error
	
	if err != nil {
		return nil, fmt.Errorf("failed to get active orders: %w", err)
	}

	// GORM автоматически парсит JSON поля если они правильно настроены в модели
	// Если items хранятся как JSONB в БД, GORM должен их распарсить автоматически

	return orders, nil
}

func (r *OrderRepositoryImpl) UpdateOrderStatus(ctx context.Context, id string, status string) error {
	// Обновляем статус в партиционированной таблице orders
	// Используем прямой SQL запрос, так как GORM может не работать с партиционированными таблицами
	sql := `UPDATE orders SET status = $1, updated_at = NOW() WHERE id = $2`
	
	result := r.db.WithContext(ctx).Exec(sql, status, id)
	
	if result.Error != nil {
		return fmt.Errorf("failed to update order status: %w", result.Error)
	}
	
	if result.RowsAffected == 0 {
		return fmt.Errorf("order %s not found", id)
	}
	
	return nil
}

// UpdateOrderBranch обновляет branch_id заказа
func (r *OrderRepositoryImpl) UpdateOrderBranch(ctx context.Context, id string, branchID string) error {
	// Обновляем branch_id в партиционированной таблице orders
	// Используем прямой SQL запрос, так как GORM может не работать с партиционированными таблицами
	sql := `UPDATE orders SET branch_id = $1, updated_at = NOW() WHERE id = $2`
	
	result := r.db.WithContext(ctx).Exec(sql, branchID, id)
	
	if result.Error != nil {
		return fmt.Errorf("failed to update order branch: %w", result.Error)
	}
	
	if result.RowsAffected == 0 {
		return fmt.Errorf("order %s not found", id)
	}
	
	return nil
}

// RedisRepositoryImpl реализация RedisRepository для Redis
type RedisRepositoryImpl struct {
	redisClient *utils.RedisClient // Конкретный тип для работы с Redis
}

// NewRedisRepository создает новую реализацию RedisRepository
func NewRedisRepository(redisClient *utils.RedisClient) RedisRepository {
	return &RedisRepositoryImpl{redisClient: redisClient}
}

func (r *RedisRepositoryImpl) SaveActiveOrder(ctx context.Context, order *models.PizzaOrder) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	// Сохраняем как JSON (для обратной совместимости)
	orderJSON, err := json.Marshal(order)
	if err != nil {
		return fmt.Errorf("failed to marshal order: %w", err)
	}
	orderKey := fmt.Sprintf("erp:order:%s", order.ID)
	return r.redisClient.SetBytes(orderKey, orderJSON, 24*time.Hour)
}

func (r *RedisRepositoryImpl) GetActiveOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	if r.redisClient == nil {
		return nil, fmt.Errorf("Redis client not available")
	}
	// Используем GetOrderBytes для получения байтов (поддержка Protobuf/JSON)
	orderBytes, err := r.GetOrderBytes(ctx, id)
	if err != nil {
		return nil, err
	}
	// Парсим JSON
	var order models.PizzaOrder
	if err := json.Unmarshal(orderBytes, &order); err != nil {
		return nil, fmt.Errorf("failed to unmarshal order: %w", err)
	}
	return &order, nil
}

func (r *RedisRepositoryImpl) GetActiveOrderIDs(ctx context.Context, branchID string) ([]string, error) {
	if r.redisClient == nil {
		return nil, fmt.Errorf("Redis client not available")
	}
	activeKey := utils.ERPActiveSetKey(branchID)
	return r.redisClient.SMembers(activeKey)
}

func (r *RedisRepositoryImpl) RemoveActiveOrder(ctx context.Context, id string, branchID string) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	orderKey := fmt.Sprintf("erp:order:%s", id)
	if err := r.redisClient.Delete(orderKey); err != nil {
		return err
	}
	// Удаляем из активного set
	activeKey := utils.ERPActiveSetKey(branchID)
	return r.redisClient.SRem(activeKey, id)
}

func (r *RedisRepositoryImpl) AddToActiveSet(ctx context.Context, id string, branchID string) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	activeKey := utils.ERPActiveSetKey(branchID)
	return r.redisClient.SAdd(activeKey, id)
}

func (r *RedisRepositoryImpl) RemoveFromActiveSet(ctx context.Context, id string, branchID string) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	activeKey := utils.ERPActiveSetKey(branchID)
	return r.redisClient.SRem(activeKey, id)
}

// Pending Orders методы
func (r *RedisRepositoryImpl) GetPendingOrderIDs(ctx context.Context) ([]string, error) {
	if r.redisClient == nil {
		return nil, fmt.Errorf("Redis client not available")
	}
	return r.redisClient.SMembers("erp:orders:pending_slots")
}

func (r *RedisRepositoryImpl) GetPendingOrder(ctx context.Context, id string) (*models.PizzaOrder, error) {
	// Используем тот же метод что и для активных заказов
	return r.GetActiveOrder(ctx, id)
}

func (r *RedisRepositoryImpl) RemovePendingOrder(ctx context.Context, id string) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	return r.redisClient.SRem("erp:orders:pending_slots", id)
}

func (r *RedisRepositoryImpl) AddPendingOrder(ctx context.Context, id string) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	return r.redisClient.SAdd("erp:orders:pending_slots", id)
}

// Проверка существования и счетчики
func (r *RedisRepositoryImpl) OrderExists(ctx context.Context, id string) (bool, error) {
	if r.redisClient == nil {
		return false, fmt.Errorf("Redis client not available")
	}
	orderKey := fmt.Sprintf("erp:order:%s", id)
	return r.redisClient.Exists(orderKey)
}

func (r *RedisRepositoryImpl) IsOrderActive(ctx context.Context, id string, branchID string) (bool, error) {
	if r.redisClient == nil {
		return false, fmt.Errorf("Redis client not available")
	}
	activeKey := utils.ERPActiveSetKey(branchID)
	return r.redisClient.SIsMember(activeKey, id)
}

func (r *RedisRepositoryImpl) IncrementProcessed(ctx context.Context) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	_, err := r.redisClient.Increment("erp:orders:processed")
	return err
}

func (r *RedisRepositoryImpl) DecrementPending(ctx context.Context) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	_, err := r.redisClient.Decrement("erp:orders:pending")
	return err
}

// Получение метаданных заказа
func (r *RedisRepositoryImpl) GetOrderVisibleAt(ctx context.Context, id string) (string, error) {
	if r.redisClient == nil {
		return "", fmt.Errorf("Redis client not available")
	}
	visibleAtKey := fmt.Sprintf("order:visible_at:%s", id)
	return r.redisClient.Get(visibleAtKey)
}

func (r *RedisRepositoryImpl) GetOrderSlotStart(ctx context.Context, id string) (string, error) {
	if r.redisClient == nil {
		return "", fmt.Errorf("Redis client not available")
	}
	slotStartKey := fmt.Sprintf("order:slot:start:%s", id)
	return r.redisClient.Get(slotStartKey)
}

// Низкоуровневые методы для работы с байтами (Protobuf/JSON)
func (r *RedisRepositoryImpl) GetOrderBytes(ctx context.Context, id string) ([]byte, error) {
	if r.redisClient == nil {
		return nil, fmt.Errorf("Redis client not available")
	}
	orderKey := fmt.Sprintf("erp:order:%s", id)
	return r.redisClient.GetBytes(orderKey)
}

func (r *RedisRepositoryImpl) SetOrderBytes(ctx context.Context, id string, data []byte, ttl time.Duration) error {
	if r.redisClient == nil {
		return fmt.Errorf("Redis client not available")
	}
	orderKey := fmt.Sprintf("erp:order:%s", id)
	return r.redisClient.SetBytes(orderKey, data, ttl)
}

