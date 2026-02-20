package services

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/utils"
)

// StationAssignmentService управляет распределением заказов по станциям
type StationAssignmentService struct {
	db        *gorm.DB
	redisUtil *utils.RedisClient
}

// NewStationAssignmentService создает новый сервис распределения по станциям
func NewStationAssignmentService(db *gorm.DB, redisUtil *utils.RedisClient) *StationAssignmentService {
	return &StationAssignmentService{
		db:        db,
		redisUtil: redisUtil,
	}
}

// AssignOrderToStations распределяет заказ по станциям при создании
// Логика: берет StationID напрямую из Recipe (обязательно должен быть указан)
// Если Recipe не найден или StationID не указан - возвращает ошибку
func (sas *StationAssignmentService) AssignOrderToStations(order *models.PizzaOrder) error {
	if sas.redisUtil == nil {
		return fmt.Errorf("Redis недоступен")
	}

	if sas.db == nil {
		return fmt.Errorf("PostgreSQL недоступен")
	}

	// Создаем маппинг заказа к станциям
	mapping := models.OrderStationMapping{
		OrderID:            order.ID,
		ItemStatuses:       make([]models.OrderItemStatus, 0, len(order.Items)),
		StationAssignments: make(map[string][]int),
		CurrentStage:       "preparation",
		CreatedAt:          time.Now(),
		UpdatedAt:          time.Now(),
	}

	// Обрабатываем каждую позицию заказа
	for itemIndex, item := range order.Items {
		// Для комбо-пиццы (½ + ½) мерджим StationIDs обеих половин,
		// для обычной — ищем рецепт по точному имени.
		stationIDsJSON, err := sas.resolveStationIDsForItem(item)
		if err != nil {
			log.Printf("❌ AssignOrderToStations: %v", err)
			return err
		}

		// Получаем массив StationIDs из JSON
		stationIDs, err := sas.parseStationIDs(stationIDsJSON)
		if err != nil {
			log.Printf("❌ AssignOrderToStations: ошибка парсинга StationIDs для '%s': %v", item.PizzaName, err)
			return fmt.Errorf("ошибка парсинга StationIDs в рецепте '%s': %w", item.PizzaName, err)
		}
		if len(stationIDs) == 0 {
			log.Printf("❌ AssignOrderToStations: StationIDs пусты для '%s'", item.PizzaName)
			return fmt.Errorf("StationIDs не указаны в рецепте '%s' (укажите хотя бы одну станцию)", item.PizzaName)
		}

		// Берем первую станцию из списка (начальная станция)
		firstStationID := stationIDs[0]

		log.Printf("📋 AssignOrderToStations: позиция %d ('%s') → маршрут: %v, первая станция: %s",
			itemIndex, item.PizzaName, stationIDs, firstStationID)

		// Проверяем, что станция существует и активна
		var station models.Station
		if err := sas.db.Where("id = ? AND deleted_at IS NULL", firstStationID).First(&station).Error; err != nil {
			log.Printf("❌ AssignOrderToStations: станция %s не найдена для рецепта '%s'", firstStationID, item.PizzaName)
			return fmt.Errorf("Станция %s не найдена для рецепта '%s' (проверьте, что станция существует и не удалена)", firstStationID, item.PizzaName)
		}

		log.Printf("✅ AssignOrderToStations: позиция %d назначена на станцию %s ('%s')",
			itemIndex, station.ID, station.Name)

		// Создаем статус позиции и привязываем к первой станции
		itemStatus := models.OrderItemStatus{
			OrderID:             order.ID,
			ItemIndex:           itemIndex,
			StationID:           station.ID,
			StationIDs:          stationIDsJSON, // Сохраняем весь список StationIDs (вкл. мерж комбо)
			CurrentStationIndex: 0,              // Начинаем с первой станции (индекс 0)
			Status:              "pending",
			UpdatedAt:           time.Now(),
		}

		// Добавляем в список позиций этой станции
		mapping.StationAssignments[station.ID] = append(mapping.StationAssignments[station.ID], itemIndex)
		// Увеличиваем счетчик очереди станции
		sas.incrementStationQueue(station.ID)

		mapping.ItemStatuses = append(mapping.ItemStatuses, itemStatus)
	}

	// Сохраняем маппинг в Redis
	if err := sas.saveOrderStationMapping(&mapping); err != nil {
		return fmt.Errorf("ошибка сохранения маппинга станций: %w", err)
	}

	// Логируем распределение по станциям
	stationSummary := make(map[string]int)
	for stationID, items := range mapping.StationAssignments {
		stationSummary[stationID] = len(items)
	}
	log.Printf("✅ AssignOrderToStations: заказ %s распределен по станциям (%d позиций)",
		order.ID, len(mapping.ItemStatuses))
	log.Printf("📊 AssignOrderToStations: распределение по станциям: %v", stationSummary)

	return nil
}

// EnsureOrderStationMapping создаёт маппинг станций для заказа «на лету», если его ещё нет в Redis
// (для заказов, созданных до появления AssignOrderToStations или попавших в Redis без маппинга)
func (sas *StationAssignmentService) EnsureOrderStationMapping(order *models.PizzaOrder) error {
	if order == nil {
		return fmt.Errorf("заказ не передан")
	}
	_, err := sas.getOrderStationMapping(order.ID)
	if err == nil {
		return nil // маппинг уже есть
	}
	log.Printf("📋 EnsureOrderStationMapping: маппинг для заказа %s не найден, создаём по рецептам", order.ID)
	return sas.AssignOrderToStations(order)
}

// GetOrderForStation возвращает заказ с учетом видимости для конкретной станции
// Логика видимости на основе capabilities:
//   - Станция с "view_composition" (Приготовка) - видит ТОЛЬКО свои позиции, назначенные на эту станцию
//   - Станция с "view_oven_queue" (Выпечка) - видит позиции от других станций, которые готовы к выпечке (ready)
//     Может работать только если позиции ready (готовы к выпечке)
//   - Станция с "order_assembly" (Упаковка) - видит ВЕСЬ заказ полностью
//     Может работать только если ВСЕ позиции ready/completed
//   - Станция без специальных capabilities - видит только свои позиции, назначенные на эту станцию
func (sas *StationAssignmentService) GetOrderForStation(order *models.PizzaOrder, stationID string) (*models.PizzaOrder, bool, error) {
	if sas.redisUtil == nil {
		return nil, false, fmt.Errorf("Redis недоступен")
	}

	// Получаем маппинг заказа
	mapping, err := sas.getOrderStationMapping(order.ID)
	if err != nil {
		// Если маппинга нет, возвращаем заказ как есть (для обратной совместимости)
		return order, true, nil
	}

	// Получаем информацию о станции
	var station models.Station
	if sas.db != nil {
		if err := sas.db.Where("id = ? AND deleted_at IS NULL", stationID).First(&station).Error; err != nil {
			return nil, false, fmt.Errorf("станция не найдена: %w", err)
		}
	}

	// Определяем, какие позиции видит эта станция
	visibleItems := make([]models.PizzaItem, 0)
	canWork := false

	// Проверяем capabilities станции
	hasOrderAssembly := contains(station.Config.Capabilities, "order_assembly")

	for _, itemStatus := range mapping.ItemStatuses {
		// ── Базовые проверки ──────────────────────────────────────────
		if itemStatus.ItemIndex < 0 || itemStatus.ItemIndex >= len(order.Items) {
			continue
		}
		item := order.Items[itemStatus.ItemIndex]
		if item.PizzaName == "" {
			continue
		}

		// ── Маршрут позиции и позиция станции в нём ──────────────────
		stationIDs, err := sas.parseStationIDs(itemStatus.StationIDs)
		if err != nil || len(stationIDs) == 0 {
			continue
		}

		myIdxInRoute := -1 // индекс НАШЕЙ станции в маршруте
		for i, sid := range stationIDs {
			if sid == stationID {
				myIdxInRoute = i
				break
			}
		}

		// ═══════════════════════════════════════════════════════════════
		// PIPELINE VISIBILITY — единая логика для ВСЕХ типов станций
		//
		// Заказ ВИДЯТ все станции пайплайна с момента создания.
		// Но РАБОТАТЬ может только та станция, на которой сейчас позиция.
		// После того как позиция УШЛА ДАЛЬШЕ — она исчезает с текущей станции.
		//
		// Исключение: order_assembly (упаковка) — видит ВСЁ всегда.
		// ═══════════════════════════════════════════════════════════════

		// Позиция уже ушла дальше по маршруту?
		alreadyPassed := itemStatus.CurrentStationIndex > myIdxInRoute
		// Позиция сейчас именно на нашей станции?
		isOnMyStation := itemStatus.StationID == stationID
		// Позиция в рабочем статусе?
		isWorkable := itemStatus.Status == "pending" || itemStatus.Status == "preparing"
		// Позиция ещё на предыдущей станции (не дошла до нас)?
		isBeforeMyStation := myIdxInRoute >= 0 && itemStatus.CurrentStationIndex < myIdxInRoute

		shouldShow := false
		canWorkOnThis := false

		if hasOrderAssembly {
			// ── УПАКОВКА: видит ВСЕ позиции заказа, работает когда все на ней или дальше ──
			if myIdxInRoute >= 0 || true {
				shouldShow = true
				// Может работать только если позиция на ЭТОЙ станции
				canWorkOnThis = isOnMyStation && isWorkable
			}
		} else if myIdxInRoute < 0 {
			// Станция НЕ в маршруте этого item — не для нас
			continue
		} else if alreadyPassed {
			// Позиция УШЛА дальше по пайплайну → НЕ показываем
			// Это заставляет заказ ИСЧЕЗНУТЬ после отметки всех позиций
			shouldShow = false
		} else if isOnMyStation {
			// Позиция СЕЙЧАС на нашей станции → показываем, можно работать
			shouldShow = true
			canWorkOnThis = isWorkable
		} else if isBeforeMyStation {
			// Позиция ещё на ПРЕДЫДУЩЕЙ станции → показываем как preview (read-only)
			// Это обеспечивает видимость заказа на ВСЕХ станциях с момента создания
			shouldShow = true
			canWorkOnThis = false
		}

		if !shouldShow {
			continue
		}

		// ── IsProcessed (состояние позиции для UI) ───────────────────
		isProcessed := false
		if alreadyPassed {
			isProcessed = true
		} else if isOnMyStation {
			isProcessed = itemStatus.Status == "ready" || itemStatus.Status == "completed"
		} else {
			// На предыдущей станции — для нас ещё не обработана
			isProcessed = false
		}

		itemCopy := item
		itemCopy.IsProcessed = &isProcessed
		visibleItems = append(visibleItems, itemCopy)
		if canWorkOnThis {
			canWork = true
		}
	}

	// Если нет видимых позиций, заказ не показываем
	if len(visibleItems) == 0 {
		return nil, false, nil
	}

	// Создаем копию заказа с видимыми позициями
	orderCopy := *order
	orderCopy.Items = visibleItems

	return &orderCopy, canWork, nil
}

// UpdateItemStatus обновляет статус позиции заказа
// При изменении статуса на "ready" проверяет, нужно ли передать заказ следующей станции
func (sas *StationAssignmentService) UpdateItemStatus(orderID string, itemIndex int, newStatus string, stationID string) error {
	if sas.redisUtil == nil {
		return fmt.Errorf("Redis недоступен")
	}

	// Получаем маппинг
	mapping, err := sas.getOrderStationMapping(orderID)
	if err != nil {
		return fmt.Errorf("маппинг не найден: %w", err)
	}

	// Находим статус позиции
	var itemStatus *models.OrderItemStatus
	for i := range mapping.ItemStatuses {
		if mapping.ItemStatuses[i].ItemIndex == itemIndex {
			itemStatus = &mapping.ItemStatuses[i]
			break
		}
	}

	if itemStatus == nil {
		return fmt.Errorf("позиция %d не найдена в заказе", itemIndex)
	}

	// Проверяем, что станция имеет право обновлять этот статус
	if itemStatus.StationID != stationID && itemStatus.Status != "ready" {
		return fmt.Errorf("станция %s не может обновлять позицию, назначенную на станцию %s",
			stationID, itemStatus.StationID)
	}

	oldStatus := itemStatus.Status
	itemStatus.Status = newStatus
	itemStatus.UpdatedAt = time.Now()

	// Обновляем временные метки
	if newStatus == "preparing" && oldStatus == "pending" {
		itemStatus.StartedAt = time.Now()
	} else if newStatus == "ready" && oldStatus != "ready" {
		itemStatus.CompletedAt = time.Now()
		// Уменьшаем счетчик очереди текущей станции
		if itemStatus.StationID != "" {
			sas.decrementStationQueue(itemStatus.StationID)
		}

		// Переходим на следующую станцию из списка StationIDs (порядок: повара → выпечка → …)
		stationIDs, err := sas.parseStationIDs(itemStatus.StationIDs)
		if err == nil && len(stationIDs) > 0 {
			nextIndex := itemStatus.CurrentStationIndex + 1
			if nextIndex < len(stationIDs) {
				// Есть следующая станция — переходим на неё
				nextStationID := stationIDs[nextIndex]
				// Проверяем, что следующая станция существует
				var nextStation models.Station
				if sas.db != nil {
					if err := sas.db.Where("id = ? AND deleted_at IS NULL", nextStationID).First(&nextStation).Error; err == nil {
						// Удаляем из старой станции
						if itemStatus.StationID != "" {
							// Удаляем из списка позиций старой станции
							if assignments, ok := mapping.StationAssignments[itemStatus.StationID]; ok {
								newAssignments := []int{}
								for _, idx := range assignments {
									if idx != itemIndex {
										newAssignments = append(newAssignments, idx)
									}
								}
								mapping.StationAssignments[itemStatus.StationID] = newAssignments
							}
						}

						// Добавляем в новую станцию
						itemStatus.StationID = nextStation.ID
						itemStatus.CurrentStationIndex = nextIndex
						itemStatus.Status = "pending" // Сбрасываем статус для новой станции
						mapping.StationAssignments[nextStation.ID] = append(mapping.StationAssignments[nextStation.ID], itemIndex)
						sas.incrementStationQueue(nextStation.ID)

						log.Printf("✅ UpdateItemStatus: позиция %d перешла на следующую станцию %s (индекс %d)",
							itemIndex, nextStation.ID, nextIndex)
					} else {
						log.Printf("⚠️ UpdateItemStatus: следующая станция %s не найдена для позиции %d", nextStationID, itemIndex)
					}
				}
			} else {
				// Нет следующей станции: позиция на последней станции, получает статус "ready"
				// Это означает, что позиция завершена на последней станции
				log.Printf("✅ UpdateItemStatus: позиция %d на последней станции (индекс %d/%d), статус установлен на 'ready' - позиция завершена",
					itemIndex, itemStatus.CurrentStationIndex, len(stationIDs)-1)
			}
		}
	}

	// Сохраняем обновленный маппинг
	if err := sas.saveOrderStationMapping(mapping); err != nil {
		return fmt.Errorf("ошибка сохранения маппинга: %w", err)
	}

	log.Printf("✅ UpdateItemStatus: заказ %s, позиция %d, статус %s → %s (станция: %s)",
		orderID, itemIndex, oldStatus, newStatus, stationID)

	return nil
}

// saveOrderStationMapping сохраняет маппинг заказа к станциям в Redis
func (sas *StationAssignmentService) saveOrderStationMapping(mapping *models.OrderStationMapping) error {
	mapping.UpdatedAt = time.Now()

	// Сериализуем в JSON
	mappingJSON, err := json.Marshal(mapping)
	if err != nil {
		return fmt.Errorf("ошибка сериализации маппинга: %w", err)
	}

	// Сохраняем в Redis
	key := fmt.Sprintf("erp:order:%s:stations", mapping.OrderID)
	return sas.redisUtil.Set(key, string(mappingJSON), 24*time.Hour)
}

// GetOrderStationMapping возвращает маппинг заказа к станциям из Redis (экспорт для контроллеров).
func (sas *StationAssignmentService) GetOrderStationMapping(orderID string) (*models.OrderStationMapping, error) {
	return sas.getOrderStationMapping(orderID)
}

// getOrderStationMapping получает маппинг заказа к станциям из Redis
func (sas *StationAssignmentService) getOrderStationMapping(orderID string) (*models.OrderStationMapping, error) {
	key := fmt.Sprintf("erp:order:%s:stations", orderID)
	mappingJSON, err := sas.redisUtil.Get(key)
	if err != nil {
		return nil, fmt.Errorf("маппинг не найден: %w", err)
	}

	var mapping models.OrderStationMapping
	if err := json.Unmarshal([]byte(mappingJSON), &mapping); err != nil {
		return nil, fmt.Errorf("ошибка десериализации маппинга: %w", err)
	}

	return &mapping, nil
}

// parseStationIDs парсит JSON массив StationIDs в []string
func (sas *StationAssignmentService) parseStationIDs(stationIDsJSON string) ([]string, error) {
	if stationIDsJSON == "" {
		return []string{}, nil
	}
	var stationIDs []string
	if err := json.Unmarshal([]byte(stationIDsJSON), &stationIDs); err != nil {
		return nil, err
	}
	return stationIDs, nil
}

// containsStation проверяет, содержится ли станция в списке
func (sas *StationAssignmentService) containsStation(stationIDs []string, stationID string) bool {
	for _, id := range stationIDs {
		if id == stationID {
			return true
		}
	}
	return false
}

// incrementStationQueue увеличивает счетчик очереди станции
func (sas *StationAssignmentService) incrementStationQueue(stationID string) {
	key := fmt.Sprintf("erp:station:%s:queue", stationID)
	_, err := sas.redisUtil.Increment(key)
	if err != nil {
		log.Printf("⚠️ incrementStationQueue: ошибка увеличения очереди станции %s: %v", stationID, err)
	}
}

// decrementStationQueue уменьшает счетчик очереди станции
func (sas *StationAssignmentService) decrementStationQueue(stationID string) {
	key := fmt.Sprintf("erp:station:%s:queue", stationID)
	_, err := sas.redisUtil.Decrement(key)
	if err != nil {
		log.Printf("⚠️ decrementStationQueue: ошибка уменьшения очереди станции %s: %v", stationID, err)
	}
}

// contains проверяет, содержит ли слайс элемент
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// ─────────────────────────────────────────────────────────────────────────────
// Хелперы для разрешения StationIDs (поддержка комбо-пицц)
// ─────────────────────────────────────────────────────────────────────────────

// resolveStationIDsForItem возвращает JSON-массив StationIDs для позиции заказа.
// Для комбо-пицц (IsCombo=true или имя вида "½ А + ½ Б") мерджит маршруты
// обеих половин в один дедуплицированный список.
func (sas *StationAssignmentService) resolveStationIDsForItem(item models.PizzaItem) (string, error) {
	halves := comboHalvesOf(item)
	if len(halves) == 0 {
		// Обычная (не комбо) пицца
		return sas.resolveRecipeStationIDsByName(item.PizzaName)
	}

	// Комбо: мерджим StationIDs из рецептов каждой половины
	seen := map[string]bool{}
	merged := []string{}
	foundAny := false

	for _, halfName := range halves {
		idsJSON, err := sas.resolveRecipeStationIDsByName(halfName)
		if err != nil {
			log.Printf("⚠️ resolveStationIDsForItem: рецепт для половины '%s' не найден: %v", halfName, err)
			continue
		}
		foundAny = true
		var ids []string
		if err := json.Unmarshal([]byte(idsJSON), &ids); err != nil {
			continue
		}
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				merged = append(merged, id)
			}
		}
	}

	if !foundAny || len(merged) == 0 {
		return "", fmt.Errorf("Recipe не найден ни для одной половины комбо-пиццы '%s' (создайте рецепты с StationIDs для каждой пиццы)", item.PizzaName)
	}

	jsonBytes, err := json.Marshal(merged)
	if err != nil {
		return "", fmt.Errorf("ошибка сериализации merged StationIDs: %w", err)
	}
	log.Printf("🔀 resolveStationIDsForItem: комбо '%s' → объединённый маршрут: %v", item.PizzaName, merged)
	return string(jsonBytes), nil
}

// resolveRecipeStationIDsByName ищет рецепт по имени и возвращает его StationIDs как JSON.
func (sas *StationAssignmentService) resolveRecipeStationIDsByName(pizzaName string) (string, error) {
	var recipe models.Recipe
	if err := sas.db.Where("name = ? AND is_active = true AND deleted_at IS NULL", pizzaName).First(&recipe).Error; err != nil {
		return "", fmt.Errorf("Recipe не найден для позиции '%s' (создайте рецепт с указанием StationIDs)", pizzaName)
	}
	stationIDs, err := recipe.GetStationIDs()
	if err != nil {
		return "", fmt.Errorf("ошибка парсинга StationIDs в рецепте '%s': %w", pizzaName, err)
	}
	if len(stationIDs) == 0 {
		return "", fmt.Errorf("StationIDs не указаны в рецепте '%s'", pizzaName)
	}
	return recipe.StationIDs, nil
}

// comboHalvesOf возвращает имена половин комбо-пиццы.
// Приоритет: поле ComboHalves; если пусто — парсит имя вида "½ Пицца А + ½ Пицца Б".
func comboHalvesOf(item models.PizzaItem) []string {
	if item.IsCombo && len(item.ComboHalves) > 0 {
		return item.ComboHalves
	}
	// Fallback: парсим из имени (вдруг IsCombo не выставлен, но формат совпадает)
	if strings.Contains(item.PizzaName, " + ") {
		parts := strings.Split(item.PizzaName, " + ")
		result := make([]string, 0, len(parts))
		for _, p := range parts {
			name := strings.TrimSpace(p)
			name = strings.TrimPrefix(name, "½ ")
			name = strings.TrimSpace(name)
			if name != "" {
				result = append(result, name)
			}
		}
		if len(result) > 1 {
			return result
		}
	}
	return nil
}

// IsOrderFullyCompleted возвращает true, если все позиции заказа прошли все свои станции (ready или completed на последней станции)
func (sas *StationAssignmentService) IsOrderFullyCompleted(mapping *models.OrderStationMapping) bool {
	if mapping == nil || len(mapping.ItemStatuses) == 0 {
		log.Printf("🔍 IsOrderFullyCompleted: mapping пустой или нет позиций")
		return false
	}
	for i := range mapping.ItemStatuses {
		st := &mapping.ItemStatuses[i]
		stationIDs, err := sas.parseStationIDs(st.StationIDs)
		if err != nil || len(stationIDs) == 0 {
			log.Printf("⚠️ IsOrderFullyCompleted: ошибка парсинга StationIDs для позиции %d: %v", st.ItemIndex, err)
			return false
		}
		lastIndex := len(stationIDs) - 1
		// Позиция завершена: на последней станции и статус ready/completed
		if st.CurrentStationIndex != lastIndex {
			log.Printf("🔍 IsOrderFullyCompleted: позиция %d еще не на последней станции (текущий индекс=%d, последний=%d)",
				st.ItemIndex, st.CurrentStationIndex, lastIndex)
			return false
		}
		if st.Status != "ready" && st.Status != "completed" {
			log.Printf("🔍 IsOrderFullyCompleted: позиция %d на последней станции, но статус не ready/completed (статус=%s)",
				st.ItemIndex, st.Status)
			return false
		}
		log.Printf("✅ IsOrderFullyCompleted: позиция %d завершена (индекс=%d/%d, статус=%s)",
			st.ItemIndex, st.CurrentStationIndex, lastIndex, st.Status)
	}
	log.Printf("✅ IsOrderFullyCompleted: ВСЕ позиции завершены, заказ полностью готов!")
	return true
}

// MarkItemReady отмечает одну конкретную позицию заказа как "ready" на данной станции.
// Возвращает true, если после этого весь заказ полностью готов (все позиции прошли все станции).
func (sas *StationAssignmentService) MarkItemReady(orderID string, stationID string, itemIndex int) (fullyCompleted bool, err error) {
	if sas.redisUtil == nil {
		return false, fmt.Errorf("Redis недоступен")
	}
	mapping, err := sas.getOrderStationMapping(orderID)
	if err != nil {
		return false, err
	}
	// Проверяем, что позиция находится на этой станции и в работе
	var itemStatus *models.OrderItemStatus
	for i := range mapping.ItemStatuses {
		if mapping.ItemStatuses[i].ItemIndex == itemIndex {
			itemStatus = &mapping.ItemStatuses[i]
			break
		}
	}
	if itemStatus == nil {
		return false, fmt.Errorf("позиция %d не найдена в заказе %s", itemIndex, orderID)
	}
	if itemStatus.StationID != stationID {
		return false, fmt.Errorf("позиция %d находится на станции %s, а не на %s", itemIndex, itemStatus.StationID, stationID)
	}
	if itemStatus.Status != "pending" && itemStatus.Status != "preparing" {
		return false, fmt.Errorf("позиция %d уже обработана (статус: %s)", itemIndex, itemStatus.Status)
	}
	// Отмечаем только эту позицию
	if err = sas.UpdateItemStatus(orderID, itemIndex, "ready", stationID); err != nil {
		log.Printf("⚠️ MarkItemReady: UpdateItemStatus order=%s item=%d: %v", orderID, itemIndex, err)
		return false, err
	}
	log.Printf("✅ MarkItemReady: позиция %d заказа %s отмечена как 'ready' на станции %s", itemIndex, orderID, stationID)

	// Проверяем, полностью ли готов заказ
	mapping, _ = sas.getOrderStationMapping(orderID)
	if mapping == nil {
		log.Printf("⚠️ MarkItemReady: не удалось получить маппинг для заказа %s после обновления", orderID)
		return false, nil
	}
	fullyCompleted = sas.IsOrderFullyCompleted(mapping)
	log.Printf("🔍 MarkItemReady: проверка завершения заказа %s: fullyCompleted=%v", orderID, fullyCompleted)
	return fullyCompleted, nil
}

// MarkStationDoneForOrder отмечает все позиции заказа на данной станции как "ready" (передаёт на следующую станцию).
// Возвращает true, если после этого весь заказ полностью готов (все позиции прошли все станции).
func (sas *StationAssignmentService) MarkStationDoneForOrder(orderID string, stationID string) (fullyCompleted bool, err error) {
	if sas.redisUtil == nil {
		return false, fmt.Errorf("Redis недоступен")
	}
	mapping, err := sas.getOrderStationMapping(orderID)
	if err != nil {
		return false, err
	}
	// Собираем индексы позиций, которые сейчас на этой станции и в работе (pending или preparing)
	var toMark []int
	for i := range mapping.ItemStatuses {
		st := &mapping.ItemStatuses[i]
		// Отмечаем только позиции, которые находятся на текущей станции и еще не обработаны
		if st.StationID == stationID && (st.Status == "pending" || st.Status == "preparing") {
			toMark = append(toMark, st.ItemIndex)
		}
	}

	// Если нет позиций для отметки, проверяем, может быть все уже отмечены
	if len(toMark) == 0 {
		log.Printf("ℹ️ MarkStationDoneForOrder: нет позиций для отметки на станции %s (возможно, все уже отмечены)", stationID)
		// Проверяем, полностью ли готов заказ
		fullyCompleted = sas.IsOrderFullyCompleted(mapping)
		log.Printf("🔍 MarkStationDoneForOrder: проверка завершения заказа %s (нет позиций для отметки): fullyCompleted=%v", orderID, fullyCompleted)
		return fullyCompleted, nil
	}

	// Отмечаем найденные позиции
	for _, itemIndex := range toMark {
		if err = sas.UpdateItemStatus(orderID, itemIndex, "ready", stationID); err != nil {
			log.Printf("⚠️ MarkStationDoneForOrder: UpdateItemStatus order=%s item=%d: %v", orderID, itemIndex, err)
			// Продолжаем с остальными, но не возвращаем ошибку - возможно, позиция уже перешла на другую станцию
		} else {
			log.Printf("✅ MarkStationDoneForOrder: позиция %d заказа %s отмечена как 'ready' на станции %s", itemIndex, orderID, stationID)
		}
	}

	// Получаем обновленный маппинг и проверяем завершение заказа
	mapping, _ = sas.getOrderStationMapping(orderID)
	if mapping == nil {
		log.Printf("⚠️ MarkStationDoneForOrder: не удалось получить маппинг для заказа %s после обновления", orderID)
		return false, nil
	}
	fullyCompleted = sas.IsOrderFullyCompleted(mapping)
	log.Printf("🔍 MarkStationDoneForOrder: проверка завершения заказа %s: fullyCompleted=%v", orderID, fullyCompleted)
	return fullyCompleted, nil
}
