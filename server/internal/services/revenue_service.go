package services

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/utils"
)

// RevenueService управляет расчётом фактической выручки из заказов (Redis + PostgreSQL).
type RevenueService struct {
	redisUtil *utils.RedisClient
	db        *gorm.DB // Доступ к PostgreSQL для чтения заказов
}

// NewRevenueService создает новый сервис выручки
func NewRevenueService(redisUtil *utils.RedisClient, db *gorm.DB) *RevenueService {
	return &RevenueService{
		redisUtil: redisUtil,
		db:        db,
	}
}

// RevenueStats содержит статистику выручки
type RevenueStats struct {
	Total           float64 `json:"total"`            // Общая выручка
	Cash            float64 `json:"cash"`             // Наличные
	Cashless        float64 `json:"cashless"`         // Безнал (карта)
	Online          float64 `json:"online"`           // Онлайн оплата
	Discounts       float64 `json:"discounts"`        // Сумма скидок
	CompletedOrders int     `json:"completed_orders"` // Количество завершенных заказов
	Change          float64 `json:"change"`           // Изменение в процентах (по сравнению с предыдущим днем)
}

// GetRevenueForDate получает выручку за указанную дату
// date - дата в формате "2006-01-02", если пустая - сегодня
func (rs *RevenueService) GetRevenueForDate(date string) (*RevenueStats, error) {
	if rs.redisUtil == nil {
		return nil, fmt.Errorf("Redis not available")
	}

	// Если дата не указана, используем сегодня
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	stats := &RevenueStats{
		Total:           0,
		Cash:            0,
		Cashless:        0,
		Online:          0,
		Discounts:       0,
		CompletedOrders: 0,
		Change:          0,
	}

	// Парсим дату для фильтрации
	targetDate, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("invalid date format: %s", date)
	}

	// ВАЛИДАЦИЯ: Проверяем, что дата находится в допустимом диапазоне (последние 12 месяцев)
	now := time.Now()
	minDate := now.AddDate(0, -12, 0) // 12 месяцев назад
	maxDate := now.AddDate(0, 0, 1)   // Завтра (для учета сегодняшнего дня)

	if targetDate.Before(minDate) {
		log.Printf("⚠️ GetRevenueForDate: дата %s слишком старая (раньше %s), возвращаем пустую статистику",
			date, minDate.Format("2006-01-02"))
		return stats, nil // Возвращаем пустую статистику вместо ошибки
	}

	if targetDate.After(maxDate) {
		log.Printf("⚠️ GetRevenueForDate: дата %s в будущем (позже %s), возвращаем пустую статистику",
			date, maxDate.Format("2006-01-02"))
		return stats, nil // Возвращаем пустую статистику вместо ошибки
	}

	targetDateStart := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 0, 0, 0, 0, time.UTC)
	targetDateEnd := targetDateStart.Add(24 * time.Hour)

	// ОПТИМИЗАЦИЯ: Сначала проверяем PostgreSQL (быстрее для исторических данных)
	// Только если данных нет в PostgreSQL, проверяем Redis
	if rs.db != nil {
		// Быстрая проверка наличия данных в PostgreSQL
		if rs.hasDataInPostgreSQL(targetDateStart, targetDateEnd) {
			pgStats := rs.getRevenueFromPostgreSQL(targetDateStart, targetDateEnd)
			if pgStats.CompletedOrders > 0 {
				log.Printf("📊 GetRevenueForDate: найдено %d заказов в PostgreSQL для даты %s", pgStats.CompletedOrders, date)
				stats = pgStats
				// Общая выручка уже рассчитана в getRevenueFromPostgreSQL
				stats.Total = stats.Cash + stats.Cashless + stats.Online

				// Рассчитываем изменение в процентах (по сравнению с предыдущим днем)
				prevDate := targetDateStart.AddDate(0, 0, -1)
				minValidDate := now.AddDate(0, -12, 0) // 12 месяцев назад

				if prevDate.After(minValidDate) || prevDate.Equal(minValidDate) {
					prevStats, _ := rs.GetRevenueForDate(prevDate.Format("2006-01-02"))
					if prevStats != nil && prevStats.Total > 0 {
						stats.Change = ((stats.Total - prevStats.Total) / prevStats.Total) * 100
					}
				}

				return stats, nil
			}
		}
	}

	// Если данных нет в PostgreSQL, проверяем Redis (только для сегодняшних/активных заказов)
	// ОПТИМИЗАЦИЯ: Для старых дат (больше 1 дня назад) не проверяем Redis
	if targetDate.Before(now.AddDate(0, 0, -1)) {
		// Для старых дат данных в Redis точно нет (они уже в PostgreSQL)
		log.Printf("📊 GetRevenueForDate: данных нет в PostgreSQL для даты %s (старая дата, Redis не проверяем)", date)
		return stats, nil
	}

	// Только для сегодня/вчера проверяем Redis
	maxArchiveOrders := 1000
	archiveKey := "erp:orders:archive"
	archiveLength, _ := rs.redisUtil.LLen(archiveKey)
	startIndex := int64(0)
	if archiveLength > int64(maxArchiveOrders) {
		startIndex = archiveLength - int64(maxArchiveOrders)
	}

	orderIDs, err := rs.redisUtil.LRange(archiveKey, startIndex, -1)
	if err != nil {
		log.Printf("⚠️ GetRevenueForDate: ошибка получения архива заказов: %v", err)
		return stats, nil
	}

	activeOrderIDs, _ := rs.redisUtil.SMembers("erp:orders:active")
	allOrderIDs := append(orderIDs, activeOrderIDs...)

	uniqueOrderIDs := make(map[string]bool)
	for _, id := range allOrderIDs {
		if id != "" {
			uniqueOrderIDs[id] = true
		}
	}

	log.Printf("📊 GetRevenueForDate: проверяем %d уникальных заказов из Redis для даты %s", len(uniqueOrderIDs), date)

	processedCount := 0
	maxProcessOrders := 2000
	for orderID := range uniqueOrderIDs {
		if processedCount >= maxProcessOrders {
			break
		}

		order, err := rs.getOrderFromRedis(orderID)
		if err != nil {
			continue
		}
		processedCount++

		if order.CreatedAt.Before(targetDateStart) || order.CreatedAt.After(targetDateEnd) || order.CreatedAt.Equal(targetDateEnd) {
			continue
		}

		status := order.Status
		if status != "delivered" && status != "ready" && status != "archived" {
			continue
		}

		orderPrice := float64(order.FinalPrice)
		if orderPrice == 0 {
			orderPrice = float64(order.TotalPrice)
		}

		paymentMethod := order.PaymentMethod
		switch paymentMethod {
		case "CASH", "cash":
			stats.Cash += orderPrice
		case "CARD", "CARD_ONLINE", "card", "card_online":
			stats.Cashless += orderPrice
		case "ONLINE", "online", "CRYPTO", "crypto":
			stats.Online += orderPrice
		default:
			stats.Cashless += orderPrice
		}

		if order.DiscountAmount > 0 {
			stats.Discounts += float64(order.DiscountAmount)
		}

		stats.CompletedOrders++
	}

	log.Printf("📊 GetRevenueForDate: обработано %d заказов из Redis, найдено %d завершенных заказов за %s",
		processedCount, stats.CompletedOrders, date)

	// Общая выручка
	stats.Total = stats.Cash + stats.Cashless + stats.Online

	// Рассчитываем изменение в процентах (по сравнению с предыдущим днем)
	// ВАЛИДАЦИЯ: Проверяем, что предыдущий день не слишком старый (в пределах 12 месяцев)
	prevDate := targetDateStart.AddDate(0, 0, -1)
	minValidDate := now.AddDate(0, -12, 0) // 12 месяцев назад

	if prevDate.After(minValidDate) || prevDate.Equal(minValidDate) {
		prevStats, _ := rs.GetRevenueForDate(prevDate.Format("2006-01-02"))
		if prevStats != nil && prevStats.Total > 0 {
			stats.Change = ((stats.Total - prevStats.Total) / prevStats.Total) * 100
		}
	} else {
		log.Printf("⚠️ GetRevenueForDate: предыдущий день %s слишком старый (раньше %s), пропускаем расчет изменения",
			prevDate.Format("2006-01-02"), minValidDate.Format("2006-01-02"))
	}

	return stats, nil
}

// GetRevenueForToday получает выручку за сегодня
func (rs *RevenueService) GetRevenueForToday() (*RevenueStats, error) {
	return rs.GetRevenueForDate("")
}

// getOrderFromRedis получает заказ из Redis
func (rs *RevenueService) getOrderFromRedis(orderID string) (*models.PizzaOrder, error) {
	// Пробуем получить из erp:order:{id}
	orderKey := fmt.Sprintf("erp:order:%s", orderID)
	orderJSON, err := rs.redisUtil.GetBytes(orderKey)
	if err == nil && len(orderJSON) > 0 {
		var order models.PizzaOrder
		if err := json.Unmarshal(orderJSON, &order); err == nil {
			return &order, nil
		}
	}

	// Пробуем получить из order:{id}
	orderKey2 := fmt.Sprintf("order:%s", orderID)
	orderJSON2, err := rs.redisUtil.GetBytes(orderKey2)
	if err == nil && len(orderJSON2) > 0 {
		var order models.PizzaOrder
		if err := json.Unmarshal(orderJSON2, &order); err == nil {
			return &order, nil
		}
	}

	return nil, fmt.Errorf("order not found: %s", orderID)
}

// hasDataInPostgreSQL быстро проверяет наличие данных в PostgreSQL за указанный период
func (rs *RevenueService) hasDataInPostgreSQL(startDate, endDate time.Time) bool {
	if rs.db == nil {
		return false
	}

	var count int64
	// Быстрая проверка наличия данных (использует индекс)
	query := `
		SELECT COUNT(*) 
		FROM orders
		WHERE created_at >= $1 
		  AND created_at < $2
		  AND status IN ('delivered', 'ready', 'archived')
		LIMIT 1
	`

	err := rs.db.Raw(query, startDate, endDate).Scan(&count).Error
	if err != nil {
		return false
	}

	return count > 0
}

// getRevenueFromPostgreSQL получает выручку из PostgreSQL за указанный период
func (rs *RevenueService) getRevenueFromPostgreSQL(startDate, endDate time.Time) *RevenueStats {
	if rs.db == nil {
		return &RevenueStats{}
	}

	stats := &RevenueStats{
		Total:           0,
		Cash:            0,
		Cashless:        0,
		Online:          0,
		Discounts:       0,
		CompletedOrders: 0,
		Change:          0,
	}

	// Быстрая проверка наличия данных перед полным запросом
	if !rs.hasDataInPostgreSQL(startDate, endDate) {
		return stats // Нет данных, возвращаем пустую статистику
	}

	// Запрос к PostgreSQL для получения завершенных заказов за указанный период
	query := `
		SELECT 
			payment_method,
			COALESCE(final_price, total_price - COALESCE(discount_amount, 0)) as final_price,
			COALESCE(discount_amount, 0) as discount_amount,
			status
		FROM orders
		WHERE created_at >= $1 
		  AND created_at < $2
		  AND status IN ('delivered', 'ready', 'archived')
	`

	rows, err := rs.db.Raw(query, startDate, endDate).Rows()
	if err != nil {
		log.Printf("⚠️ getRevenueFromPostgreSQL: ошибка запроса: %v", err)
		return stats
	}
	defer func() {
		if err := rows.Close(); err != nil {
			log.Printf("⚠️ getRevenueFromPostgreSQL: ошибка закрытия rows: %v", err)
		}
	}()

	for rows.Next() {
		var paymentMethod sql.NullString
		var finalPrice int
		var discountAmount int
		var status string

		err := rows.Scan(&paymentMethod, &finalPrice, &discountAmount, &status)
		if err != nil {
			log.Printf("⚠️ getRevenueFromPostgreSQL: ошибка сканирования: %v", err)
			continue
		}

		orderPrice := float64(finalPrice)

		// Разбиваем по типам оплаты
		pm := paymentMethod.String
		switch pm {
		case "CASH", "cash":
			stats.Cash += orderPrice
		case "CARD", "CARD_ONLINE", "card", "card_online":
			stats.Cashless += orderPrice
		case "ONLINE", "online", "CRYPTO", "crypto":
			stats.Online += orderPrice
		default:
			// По умолчанию считаем как безнал
			stats.Cashless += orderPrice
		}

		// Учитываем скидки
		if discountAmount > 0 {
			stats.Discounts += float64(discountAmount)
		}

		stats.CompletedOrders++
	}

	// Общая выручка
	stats.Total = stats.Cash + stats.Cashless + stats.Online

	return stats
}
