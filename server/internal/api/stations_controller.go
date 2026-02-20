package api

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/services"
	"zephyrvpn/server/internal/utils"
)

type StationsController struct {
	db        *gorm.DB
	redisUtil *utils.RedisClient
}

func NewStationsController(db *gorm.DB, redisUtil *utils.RedisClient) *StationsController {
	return &StationsController{
		db:        db,
		redisUtil: redisUtil,
	}
}

// GetStations получает список всех активных станций из PostgreSQL
// GET /api/v1/erp/stations
func (sc *StationsController) GetStations(c *gin.Context) {
	if sc.db == nil {
		c.JSON(http.StatusOK, gin.H{
			"stations": []map[string]interface{}{},
			"count":    0,
		})
		return
	}

	var dbStations []models.Station
	if err := sc.db.Where("deleted_at IS NULL").Find(&dbStations).Error; err != nil {
		log.Printf("❌ GetStations: ошибка получения станций из БД: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to fetch stations",
		})
		return
	}

	// Оптимизация: используем Redis Pipeline для батчевого получения данных
	// Вместо N+1 запросов делаем один батч-запрос
	stations := make([]map[string]interface{}, 0, len(dbStations))

	if sc.redisUtil != nil && len(dbStations) > 0 {
		// Подготавливаем ключи для батчевого запроса
		queueKeys := make([]string, 0, len(dbStations))
		sessionKeys := make([]string, 0, len(dbStations))

		for _, dbStation := range dbStations {
			queueKeys = append(queueKeys, fmt.Sprintf("erp:station:%s:queue", dbStation.ID))
			sessionKeys = append(sessionKeys, fmt.Sprintf("erp:station:%s:session", dbStation.ID))
		}

		// Используем Pipeline для батчевого выполнения
		pipe := sc.redisUtil.Pipeline()
		ctx := sc.redisUtil.Context()

		// Добавляем команды Get для queue counts
		queueCmds := make([]*redis.StringCmd, len(queueKeys))
		for i, key := range queueKeys {
			queueCmds[i] = pipe.Get(ctx, key)
		}

		// Добавляем команды Exists для session checks (Exists возвращает IntCmd)
		sessionCmds := make([]*redis.IntCmd, len(sessionKeys))
		for i, key := range sessionKeys {
			sessionCmds[i] = pipe.Exists(ctx, key)
		}

		// Выполняем все команды одним батчем
		_, err := pipe.Exec(ctx)
		if err != nil && err != redis.Nil {
			log.Printf("⚠️ GetStations: ошибка Redis Pipeline: %v", err)
		}

		// Обрабатываем результаты
		for i, dbStation := range dbStations {
			stationMap := dbStation.ToMap()

			// Получаем queue_count из результата Pipeline
			if queueVal, err := queueCmds[i].Result(); err == nil {
				var count int
				if _, err := fmt.Sscanf(queueVal, "%d", &count); err == nil {
					stationMap["queue_count"] = count
				}
			}

			// Получаем статус online из результата Pipeline
			if hasSession, err := sessionCmds[i].Result(); err == nil && hasSession > 0 {
				stationMap["status"] = "online"
			} else {
				stationMap["status"] = "offline"
			}

			stations = append(stations, stationMap)
		}
	} else {
		// Если Redis недоступен, используем данные только из БД
		for _, dbStation := range dbStations {
			stationMap := dbStation.ToMap()
			if dbStation.Status == "" {
				stationMap["status"] = "offline"
			}
			stations = append(stations, stationMap)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"stations": stations,
		"count":    len(stations),
	})
}

// GetCapabilities получает список доступных capabilities и категорий
// GET /api/v1/erp/stations/capabilities
func (sc *StationsController) GetCapabilities(c *gin.Context) {
	capabilities := []map[string]interface{}{
		{
			"key":         "view_composition",
			"label":       "Подготовка/Начинка",
			"description": "Работа с ингредиентами и начинкой",
			"icon":        "Utensils",
		},
		{
			"key":         "view_oven_queue",
			"label":       "Выпекание/Печь",
			"description": "Управление очередью печи",
			"icon":        "Flame",
		},
		{
			"key":         "order_assembly",
			"label":       "Сборка/Комплектация",
			"description": "Сборка и упаковка заказов",
			"icon":        "Package",
		},
	}

	categories := []map[string]interface{}{
		{"id": "pizza", "label": "Пицца"},
		{"id": "appetizers", "label": "Закуски"},
		{"id": "drinks", "label": "Напитки"},
		{"id": "consumables", "label": "Расходники"}, // Салфетки, ложки и т.д.
	}

	c.JSON(http.StatusOK, gin.H{
		"capabilities": capabilities,
		"categories":   categories,
	})
}

// CreateStation создает новую станцию в PostgreSQL
// POST /api/v1/erp/stations
func (sc *StationsController) CreateStation(c *gin.Context) {
	if sc.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Database not available",
		})
		return
	}

	var req struct {
		Name     string                 `json:"name" binding:"required"`
		Config   map[string]interface{} `json:"config" binding:"required"`
		BranchID string                 `json:"branch_id"` // Опционально
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	// Валидация: имя не должно быть пустым
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Station name is required",
		})
		return
	}

	// Валидация: категории должны быть выбраны
	categories, ok := req.Config["categories"].([]interface{})
	if !ok || len(categories) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "At least one category must be selected",
		})
		return
	}

	// Извлекаем данные из config
	icon := "ChefHat"
	if iconVal, ok := req.Config["icon"].(string); ok {
		icon = iconVal
	}

	capabilities := []string{}
	if caps, ok := req.Config["capabilities"].([]interface{}); ok {
		for _, cap := range caps {
			if capStr, ok := cap.(string); ok {
				capabilities = append(capabilities, capStr)
			}
		}
	}

	categoryStrings := []string{}
	for _, cat := range categories {
		if catStr, ok := cat.(string); ok {
			categoryStrings = append(categoryStrings, catStr)
		}
	}

	// Используем дефолтный branch_id если не указан
	branchID := req.BranchID
	if branchID == "" {
		var branch models.Branch
		if err := sc.db.Where("is_active = ?", true).First(&branch).Error; err == nil {
			branchID = branch.ID
		}
		// Если не найден активный филиал, оставляем пустым - будет ошибка валидации
	}

	// Создаем станцию в БД
	station := models.Station{
		ID:         uuid.New().String(), // Генерируем UUID в коде
		Name:       req.Name,
		Icon:       icon,
		Status:     "offline",
		QueueCount: 0,
		BranchID:   branchID,
		Config: models.StationConfig{
			Icon:          icon,
			Capabilities:  capabilities,
			Categories:    categoryStrings,
			TriggerStatus: getString(req.Config, "trigger_status"),
			TargetStatus:  getString(req.Config, "target_status"),
		},
	}

	if err := sc.db.Create(&station).Error; err != nil {
		log.Printf("❌ CreateStation: ошибка создания станции в БД: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to create station",
		})
		return
	}

	log.Printf("✅ Создана станция: %s (ID: %s)", req.Name, station.ID)

	c.JSON(http.StatusCreated, station.ToMap())
}

// getString безопасно извлекает строку из map
func getString(m map[string]interface{}, key string) string {
	if val, ok := m[key].(string); ok {
		return val
	}
	return ""
}

// UpdateStation обновляет станцию в PostgreSQL
// PUT /api/v1/erp/stations/:id
func (sc *StationsController) UpdateStation(c *gin.Context) {
	if sc.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Database not available",
		})
		return
	}

	id := c.Param("id")

	// Получаем существующую станцию из БД
	var station models.Station
	if err := sc.db.Where("id = ? AND deleted_at IS NULL", id).First(&station).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Station not found",
		})
		return
	}

	// Обновляем данные из запроса
	var req struct {
		Name   string                 `json:"name"`
		Config map[string]interface{} `json:"config"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	// Валидация: имя не должно быть пустым (если передано)
	if req.Name != "" {
		station.Name = req.Name
	} else if req.Name == "" && req.Config == nil {
		// Если имя пустое и нет config, это ошибка
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Station name cannot be empty",
		})
		return
	}

	// Валидация: категории должны быть выбраны
	if req.Config != nil {
		if categories, ok := req.Config["categories"].([]interface{}); ok {
			if len(categories) == 0 {
				c.JSON(http.StatusBadRequest, gin.H{
					"error": "At least one category must be selected",
				})
				return
			}
		}

		// Обновляем config
		if icon, ok := req.Config["icon"].(string); ok {
			station.Icon = icon
			station.Config.Icon = icon
		}

		if capabilities, ok := req.Config["capabilities"].([]interface{}); ok {
			caps := []string{}
			for _, cap := range capabilities {
				if capStr, ok := cap.(string); ok {
					caps = append(caps, capStr)
				}
			}
			station.Config.Capabilities = caps
		}

		if categories, ok := req.Config["categories"].([]interface{}); ok {
			cats := []string{}
			for _, cat := range categories {
				if catStr, ok := cat.(string); ok {
					cats = append(cats, catStr)
				}
			}
			station.Config.Categories = cats
		}

		if triggerStatus, ok := req.Config["trigger_status"].(string); ok {
			station.Config.TriggerStatus = triggerStatus
		}

		if targetStatus, ok := req.Config["target_status"].(string); ok {
			station.Config.TargetStatus = targetStatus
		}
	}

	// Сохраняем обновленную станцию в БД
	// Используем Updates() для частичного обновления только измененных полей
	updates := map[string]interface{}{
		"name":   station.Name,
		"icon":   station.Icon,
		"config": station.Config,
	}

	if err := sc.db.Model(&station).Updates(updates).Error; err != nil {
		log.Printf("❌ UpdateStation: ошибка обновления станции в БД: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to update station",
		})
		return
	}

	log.Printf("✅ Обновлена станция: %s (ID: %s)", station.Name, id)

	c.JSON(http.StatusOK, station.ToMap())
}

// DeleteStation удаляет станцию из PostgreSQL (soft delete)
// DELETE /api/v1/erp/stations/:id
func (sc *StationsController) DeleteStation(c *gin.Context) {
	if sc.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Database not available",
		})
		return
	}

	id := c.Param("id")

	// Проверяем существование станции
	var station models.Station
	if err := sc.db.Where("id = ? AND deleted_at IS NULL", id).First(&station).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Station not found",
		})
		return
	}

	// Soft delete (GORM автоматически установит deleted_at)
	if err := sc.db.Delete(&station).Error; err != nil {
		log.Printf("❌ DeleteStation: ошибка удаления станции из БД: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to delete station",
		})
		return
	}

	log.Printf("✅ Удалена станция (ID: %s)", id)

	c.JSON(http.StatusOK, gin.H{
		"message": "Station deleted successfully",
		"id":      id,
	})
}

// UpdateOrderItemStatus обновляет статус позиции заказа на станции
// PUT /api/v1/erp/stations/:id/orders/:order_id/items/:item_index
func (sc *StationsController) UpdateOrderItemStatus(c *gin.Context) {
	if sc.db == nil || sc.redisUtil == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Database or Redis not available",
		})
		return
	}

	stationID := c.Param("id") // Используем :id вместо :station_id для совместимости с другими роутами
	orderID := c.Param("order_id")
	itemIndexStr := c.Param("item_index")

	// Парсим item_index
	var itemIndex int
	if _, err := fmt.Sscanf(itemIndexStr, "%d", &itemIndex); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Invalid item_index",
		})
		return
	}

	// Получаем новый статус из тела запроса
	var req struct {
		Status string `json:"status" binding:"required"` // "preparing", "ready", "completed"
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request body",
			"details": err.Error(),
		})
		return
	}

	// Валидация статуса
	validStatuses := map[string]bool{
		"preparing": true,
		"ready":     true,
		"completed": true,
	}
	if !validStatuses[req.Status] {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("Invalid status. Allowed: preparing, ready, completed"),
		})
		return
	}

	// Создаем сервис для обновления статуса
	stationAssignService := services.NewStationAssignmentService(sc.db, sc.redisUtil)

	// Обновляем статус позиции
	if err := stationAssignService.UpdateItemStatus(orderID, itemIndex, req.Status, stationID); err != nil {
		log.Printf("❌ UpdateOrderItemStatus: ошибка обновления статуса: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to update item status",
			"details": err.Error(),
		})
		return
	}

	log.Printf("✅ UpdateOrderItemStatus: заказ %s, позиция %d, статус %s (станция: %s)",
		orderID, itemIndex, req.Status, stationID)

	// ═══════════════════════════════════════════════════════════════════
	// CRITICAL: Broadcast через WebSocket — ВСЕ станции узнают об изменении.
	// Без этого другие KDS не обновляются в реальном времени!
	// ═══════════════════════════════════════════════════════════════════
	// Получаем обновлённый маппинг для broadcast
	mappingKey := fmt.Sprintf("erp:order:%s:stations", orderID)
	var broadcastMapping interface{}
	if raw, err := sc.redisUtil.Get(mappingKey); err == nil {
		var m map[string]interface{}
		if json.Unmarshal([]byte(raw), &m) == nil {
			broadcastMapping = m
		}
	}

	BroadcastERPUpdate("item_status_change", map[string]interface{}{
		"order_id":   orderID,
		"item_index": itemIndex,
		"status":     req.Status,
		"station_id": stationID,
		"mapping":    broadcastMapping,
	})

	// Если заказ полностью готов (все позиции отмечены на последней станции) — снимаем с KDS и переводим в «Готов и ждёт курьера»
	if req.Status == "ready" || req.Status == "completed" {
		mapping, errGet := stationAssignService.GetOrderStationMapping(orderID)
		if errGet == nil && mapping != nil && stationAssignService.IsOrderFullyCompleted(mapping) {
			branchID := ""
			if orderRaw, errOrder := sc.redisUtil.Get("erp:order:" + orderID); errOrder == nil {
				var orderObj struct {
					BranchID string `json:"branch_id"`
				}
				if json.Unmarshal([]byte(orderRaw), &orderObj) == nil {
					branchID = orderObj.BranchID
				}
			}
			activeKey := utils.ERPActiveSetKey(branchID)
			sc.redisUtil.SRem(activeKey, orderID)
			sc.redisUtil.Increment("erp:orders:processed")
			sc.redisUtil.Decrement("erp:orders:pending")
			log.Printf("✅ UpdateOrderItemStatus: заказ %s полностью готов — снят с KDS (active), статус «Готов и ждёт курьера»", orderID)
			BroadcastERPUpdate("order_ready_for_delivery", map[string]interface{}{
				"order_id": orderID,
				"message":  "Заказ готов к доставке",
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message":    "Item status updated successfully",
		"order_id":   orderID,
		"item_index": itemIndex,
		"status":     req.Status,
		"station_id": stationID,
	})
}

// GetStationQueue получает очередь заказов для конкретной станции с полным маппингом
// GET /api/v1/erp/stations/:id/queue
func (sc *StationsController) GetStationQueue(c *gin.Context) {
	if sc.db == nil || sc.redisUtil == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Database or Redis not available",
		})
		return
	}

	stationID := c.Param("id")

	// Проверяем существование станции
	var station models.Station
	if err := sc.db.Where("id = ? AND deleted_at IS NULL", stationID).First(&station).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Station not found",
		})
		return
	}

	// Получаем список ID активных заказов по филиалу станции (erp:orders:active или erp:orders:active:{branch_id})
	activeKey := utils.ERPActiveSetKey(station.BranchID)
	orderIDs, err := sc.redisUtil.SMembers(activeKey)
	if err != nil {
		log.Printf("❌ GetStationQueue: ошибка получения активных заказов: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to fetch orders",
		})
		return
	}

	log.Printf("🔍 GetStationQueue: станция %s ('%s') branch=%s, ключ=%s, заказов=%d (при создании заказа выбирайте ту же точку выдачи)", stationID, station.Name, station.BranchID, activeKey, len(orderIDs))
	if len(orderIDs) > 0 {
		log.Printf("📋 GetStationQueue: активные orderIDs: %v", orderIDs)
	}

	// Создаем сервис для работы с маппингами
	stationAssignService := services.NewStationAssignmentService(sc.db, sc.redisUtil)

	result := make([]map[string]interface{}, 0)
	now := time.Now().UTC() // Текущее время для фильтрации по VisibleAt

	// Счетчики для статистики
	notFoundInRedis := 0
	visibleAtNotReached := 0
	noMapping := 0
	filteredOut := 0
	degradedMode := 0 // Заказы показанные без маппинга (graceful degradation)

	// ═══════════════════════════════════════════════════════════════════
	// HIGHLOAD: Batch-read всех заказов через Redis Pipeline
	// Вместо N отдельных GET запросов — один Pipeline batch
	// ═══════════════════════════════════════════════════════════════════
	type orderEntry struct {
		ID    string
		Order *models.PizzaOrder
	}
	validOrders := make([]orderEntry, 0, len(orderIDs))

	if len(orderIDs) > 0 {
		pipe := sc.redisUtil.Pipeline()
		ctx := sc.redisUtil.Context()

		// 1) Batch GET всех заказов
		orderCmds := make([]*redis.StringCmd, len(orderIDs))
		for i, oid := range orderIDs {
			orderCmds[i] = pipe.Get(ctx, fmt.Sprintf("erp:order:%s", oid))
		}

		// 2) Batch GET всех маппингов станций
		mappingCmds := make([]*redis.StringCmd, len(orderIDs))
		for i, oid := range orderIDs {
			mappingCmds[i] = pipe.Get(ctx, fmt.Sprintf("erp:order:%s:stations", oid))
		}

		_, _ = pipe.Exec(ctx) // Выполняем batch (ошибки отдельных ключей — норма)

		// 3) Парсим результаты
		for i, oid := range orderIDs {
			orderJSON, err := orderCmds[i].Result()
			if err != nil {
				notFoundInRedis++
				// Ленивая очистка: удаляем несуществующий заказ из active филиала
				sc.redisUtil.SRem(activeKey, oid)
				continue
			}

			var order models.PizzaOrder
			if err := json.Unmarshal([]byte(orderJSON), &order); err != nil {
				notFoundInRedis++
				continue
			}

			// VisibleAt фильтрация
			if !order.VisibleAt.IsZero() && now.Before(order.VisibleAt) {
				visibleAtNotReached++
				continue
			}

			// Заказ без позиций — пропускаем
			if len(order.Items) == 0 {
				continue
			}

			// Очищаем позиции с пустым PizzaName (но НЕ убиваем весь заказ!)
			cleanItems := make([]models.PizzaItem, 0, len(order.Items))
			for _, item := range order.Items {
				if item.PizzaName != "" && item.PizzaName != "undefined" {
					cleanItems = append(cleanItems, item)
				}
			}
			if len(cleanItems) == 0 {
				continue // Все позиции пустые — нечего показывать
			}
			order.Items = cleanItems

			validOrders = append(validOrders, orderEntry{ID: oid, Order: &order})
		}

		// 4) Парсим маппинги (по индексу из orderIDs)
		// Строим map для быстрого доступа
		type mappingEntry struct {
			Mapping *models.OrderStationMapping
			Raw     string
		}
		mappingsMap := make(map[string]*mappingEntry, len(orderIDs))
		for i, oid := range orderIDs {
			raw, err := mappingCmds[i].Result()
			if err != nil {
				continue // Нет маппинга — нормально, обработаем ниже
			}
			var mapping models.OrderStationMapping
			if err := json.Unmarshal([]byte(raw), &mapping); err != nil {
				continue
			}
			mappingsMap[oid] = &mappingEntry{Mapping: &mapping, Raw: raw}
		}

		// ═══════════════════════════════════════════════════════════════
		// Обрабатываем каждый валидный заказ
		// Принцип: GRACEFUL DEGRADATION — заказ ВСЕГДА показывается,
		// даже если маппинг не создан/сломан. Лучше показать лишнее,
		// чем потерять заказ на KDS.
		// ═══════════════════════════════════════════════════════════════
		for _, entry := range validOrders {
			order := entry.Order

			// Проверяем: если заказ доставлен/завершен — удаляем из active филиала
			if order.Status == "delivered" || order.Status == "completed" {
				sc.redisUtil.SRem(activeKey, entry.ID)
				continue
			}

			// Пробуем получить/создать маппинг
			me := mappingsMap[entry.ID]
			var mapping *models.OrderStationMapping

			if me != nil && me.Mapping != nil {
				// Валидируем маппинг: все item_index в пределах Items
				valid := true
				for _, is := range me.Mapping.ItemStatuses {
					if is.ItemIndex < 0 || is.ItemIndex >= len(order.Items) {
						valid = false
						break
					}
				}
				if valid {
					mapping = me.Mapping
				} else {
					// Битый маппинг — удаляем, пересоздадим
					log.Printf("⚠️ GetStationQueue: заказ %s имеет БИТЫЙ маппинг, удаляем и пересоздаём", order.ID)
					sc.redisUtil.Delete(fmt.Sprintf("erp:order:%s:stations", order.ID))
					mapping = nil
				}
			}

			// Если маппинга нет — пробуем создать (один раз, не блокируя)
			if mapping == nil {
				if err := stationAssignService.EnsureOrderStationMapping(order); err != nil {
					// ═══════════════════════════════════════════════════════
					// GRACEFUL DEGRADATION: маппинг не создался (нет рецепта,
					// станция удалена и т.д.). Показываем заказ КАК ЕСТЬ со
					// ВСЕМИ позициями — повар увидит и приготовит.
					// ═══════════════════════════════════════════════════════
					log.Printf("⚠️ GetStationQueue [DEGRADED]: заказ %s показан БЕЗ маппинга (причина: %v)", order.ID, err)
					degradedMode++
					order.CanWork = true

					result = append(result, map[string]interface{}{
						"order": order,
						"mapping": map[string]interface{}{
							"order_id":      order.ID,
							"item_statuses": []models.OrderItemStatus{},
							"current_stage": "preparation",
							"degraded":      true, // Флаг для фронта
							"error":         err.Error(),
						},
					})
					continue
				}
				// Маппинг создан — читаем из Redis
				mappingKey := fmt.Sprintf("erp:order:%s:stations", order.ID)
				raw, err := sc.redisUtil.Get(mappingKey)
				if err == nil {
					var m models.OrderStationMapping
					if json.Unmarshal([]byte(raw), &m) == nil {
						mapping = &m
					}
				}
			}

			// Финальный fallback: если маппинга всё ещё нет — degraded mode
			if mapping == nil {
				noMapping++
				log.Printf("⚠️ GetStationQueue [DEGRADED]: заказ %s — маппинг так и не создан, показываем все позиции", order.ID)
				order.CanWork = true
				degradedMode++
				result = append(result, map[string]interface{}{
					"order": order,
					"mapping": map[string]interface{}{
						"order_id":      order.ID,
						"item_statuses": []models.OrderItemStatus{},
						"current_stage": "preparation",
						"degraded":      true,
					},
				})
				continue
			}

			// ═══════════════════════════════════════════════════════════════
			// PIPELINE VISIBILITY:
			// 1) Вызываем GetOrderForStation ТОЛЬКО для canWork + relevance check.
			// 2) В ответ кладём ОРИГИНАЛЬНЫЙ order (с правильными item indices).
			// 3) Mapping.ItemStatuses фильтруем ПО ПАЙПЛАЙНУ: оставляем только те
			//    позиции, где наша станция есть в маршруте И позиция ещё не ушла дальше.
			//    Это гарантирует, что:
			//    • Заказ ВИДНО на ВСЕХ станциях пайплайна сразу после создания.
			//    • canWork = true только для текущей станции.
			//    • Заказ ИСЧЕЗАЕТ после отметки и передачи дальше.
			// ═══════════════════════════════════════════════════════════════

			_, canWork, err := stationAssignService.GetOrderForStation(order, stationID)
			if err != nil {
				filteredOut++
				log.Printf("⚠️ GetStationQueue: ошибка фильтрации заказа %s: %v", order.ID, err)
				continue
			}

			// Фильтруем ItemStatuses: оставляем позиции, где наша станция в пайплайне
			// Двухколоночный лайаут: позиция после отметки остаётся видимой как "отмеченная",
			// заказ исчезает только когда ВСЕ позиции отмечены (ушли на следующую станцию).
			// Поэтому включаем и позиции "только что переданные" (CurrentStationIndex == myIdx+1).
			filteredStatuses := make([]models.OrderItemStatus, 0, len(mapping.ItemStatuses))
			for _, is := range mapping.ItemStatuses {
				var pipelineIDs []string
				if is.StationIDs != "" {
					_ = json.Unmarshal([]byte(is.StationIDs), &pipelineIDs)
				}

				myIdx := -1
				for i, sid := range pipelineIDs {
					if sid == stationID {
						myIdx = i
						break
					}
				}

				if myIdx < 0 {
					continue
				}

				// Позиция ушла дальше чем на одну станцию — не показываем
				if is.CurrentStationIndex > myIdx+1 {
					continue
				}

				// Позиция "только что переданная" (уже на следующей станции) — показываем как отмеченную
				if is.CurrentStationIndex == myIdx+1 {
					statusCopy := is
					statusCopy.Status = "completed" // для UI: чекмарк, без кнопки
					filteredStatuses = append(filteredStatuses, statusCopy)
					continue
				}

				filteredStatuses = append(filteredStatuses, is)
			}

			if len(filteredStatuses) == 0 {
				filteredOut++
				continue
			}

			// Двухколоночный лайаут: заказ исчезает только когда ВСЕ позиции отмечены.
			// Если все позиции в списке — "completed" (только что переданные), значит всё сделано, заказ убираем.
			allJustSent := true
			for _, fs := range filteredStatuses {
				if fs.Status != "completed" {
					allJustSent = false
					break
				}
			}
			if allJustSent {
				filteredOut++
				continue
			}

			// Возвращаем ОРИГИНАЛЬНЫЙ order (item indices совпадают с mapping)
			order.CanWork = canWork
			result = append(result, map[string]interface{}{
				"order": order,
				"mapping": map[string]interface{}{
					"order_id":      mapping.OrderID,
					"item_statuses": filteredStatuses,
					"current_stage": mapping.CurrentStage,
					"created_at":    mapping.CreatedAt,
					"updated_at":    mapping.UpdatedAt,
				},
			})
		}
	}

	// Сортируем заказы по времени создания (старые первыми - им нужен приоритет)
	sort.Slice(result, func(i, j int) bool {
		orderI, okI := result[i]["order"].(*models.PizzaOrder)
		orderJ, okJ := result[j]["order"].(*models.PizzaOrder)
		if !okI || !okJ {
			return false
		}
		timeI := orderI.CreatedAt
		timeJ := orderJ.CreatedAt
		if timeI.IsZero() {
			timeI = time.Unix(0, 0)
		}
		if timeJ.IsZero() {
			timeJ = time.Unix(0, 0)
		}
		return timeI.Before(timeJ)
	})

	// Логируем статистику (только при наличии данных или проблем)
	if len(orderIDs) > 0 || notFoundInRedis > 0 || degradedMode > 0 {
		log.Printf("📊 GetStationQueue: станция %s ('%s') | active=%d → показано=%d | degraded=%d | not_found=%d | no_visible_at=%d | no_mapping=%d | filtered=%d",
			stationID, station.Name, len(orderIDs), len(result), degradedMode, notFoundInRedis, visibleAtNotReached, noMapping, filteredOut)
	}

	c.JSON(http.StatusOK, gin.H{
		"orders":       result,
		"count":        len(result),
		"station_id":   stationID,
		"station_name": station.Name,
		"branch_id":    station.BranchID,
	})
}
