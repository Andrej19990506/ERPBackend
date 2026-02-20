package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Branch представляет филиал/точку продаж
type Branch struct {
	ID            string         `json:"id" gorm:"type:uuid;primaryKey"`
	Name          string         `json:"name" gorm:"type:varchar(255);not null"`
	Address       string         `json:"address" gorm:"type:text"`
	City          string         `json:"city" gorm:"type:varchar(100);index"`                    // Город, где находится филиал
	Phone         string         `json:"phone" gorm:"type:varchar(50)"`                           // Телефон точки
	Email         string         `json:"email" gorm:"type:varchar(255)"`                         // Email филиала
	ManagerName   string         `json:"manager_name" gorm:"type:varchar(255)"`                  // Кто отвечает за филиал
	Latitude      *float64       `json:"latitude" gorm:"type:decimal(10,8)"`                    // Широта (координаты на карте)
	Longitude     *float64       `json:"longitude" gorm:"type:decimal(11,8)"`                    // Долгота (координаты на карте)
	Timezone      string         `json:"timezone" gorm:"type:varchar(50);"`                      // Часовой пояс (IANA timezone), например "Asia/Krasnoyarsk"
	Schedule      json.RawMessage `json:"schedule" gorm:"type:jsonb"`                            // Расписание работы (JSONB)
	BranchType    string         `json:"branch_type" gorm:"type:varchar(50);default:'dine_in'"`   // Тип филиала: "dine_in", "delivery_only", "dark_kitchen", "pickup_only"
	AcceptedPayments json.RawMessage `json:"accepted_payments" gorm:"type:jsonb;default:'[]'"`  // Платежные методы: ["cash", "card", "online"]
	LegalEntityID *string        `json:"legal_entity_id" gorm:"type:uuid;index;not null"`        // Связь с ИП (один ко многим)
	SuperAdminID  *string        `json:"super_admin_id" gorm:"type:uuid;index"`                 // Связь с аккаунтом (опционально)
	IsActive      bool           `json:"is_active" gorm:"default:true"`
	
	// Версионирование для кэша
	Version       int64          `json:"version" gorm:"default:1"`                               // Инкрементируется при каждом обновлении
	
	// Экстренное закрытие
	IsTemporaryClosed     bool       `json:"is_temporary_closed" gorm:"default:false"`                    // Временно закрыт
	TemporaryClosedUntil  *time.Time `json:"temporary_closed_until,omitempty" gorm:"type:timestamptz"`   // Закрыт до (nil = до ручного открытия)
	TemporaryClosedReason string    `json:"temporary_closed_reason" gorm:"type:varchar(255)"`            // Причина закрытия: "авария", "санитарный день"
	
	// Плановые выходные / праздники
	ClosedDates json.RawMessage `json:"closed_dates" gorm:"type:jsonb;default:'[]'"` // Массив дат: ["2024-01-01", "2024-01-07"]
	
	// Аудит
	CreatedAt     time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt     time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	CreatedBy     string         `json:"created_by" gorm:"type:varchar(255)"`                    // Кто создал (user_id из auth-service)
	UpdatedBy     string         `json:"updated_by" gorm:"type:varchar(255)"`                    // Кто обновил (user_id из auth-service)
	DeletedAt     gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`

	// Связи (для Preload)
	LegalEntity *LegalEntity `json:"legal_entity,omitempty" gorm:"foreignKey:LegalEntityID;references:ID"`
}

// TableName указывает имя таблицы
func (Branch) TableName() string {
	return "branches"
}

// BeforeCreate генерирует UUID и устанавливает версию
func (b *Branch) BeforeCreate(tx *gorm.DB) error {
	if b.ID == "" {
		b.ID = uuid.New().String()
	}
	if b.Version == 0 {
		b.Version = 1
	}
	return nil
}

// BeforeUpdate инкрементирует версию при обновлении
func (b *Branch) BeforeUpdate(tx *gorm.DB) error {
	b.Version++
	return nil
}

// HasValidCoordinates проверяет наличие валидных координат
func (b *Branch) HasValidCoordinates() bool {
	return b.Latitude != nil && b.Longitude != nil &&
		*b.Latitude >= -90 && *b.Latitude <= 90 &&
		*b.Longitude >= -180 && *b.Longitude <= 180
}

// IsDarkKitchen проверяет, является ли филиал dark kitchen (только доставка, без приема гостей)
func (b *Branch) IsDarkKitchen() bool {
	return b.BranchType == "dark_kitchen"
}

// IsDeliveryOnly проверяет, принимает ли филиал только доставку (без зала и без самовывоза)
func (b *Branch) IsDeliveryOnly() bool {
	return b.BranchType == "delivery_only" || b.BranchType == "dark_kitchen"
}

// IsPickupOnly проверяет, принимает ли филиал только самовывоз (без доставки и без зала)
func (b *Branch) IsPickupOnly() bool {
	return b.BranchType == "pickup_only"
}

// SupportsDelivery проверяет, поддерживает ли филиал доставку
// dine_in - поддерживает, delivery_only - поддерживает, dark_kitchen - поддерживает, pickup_only - не поддерживает
func (b *Branch) SupportsDelivery() bool {
	return b.BranchType == "dine_in" || b.BranchType == "delivery_only" || b.BranchType == "dark_kitchen"
}

// SupportsPickup проверяет, поддерживает ли филиал самовывоз
// dine_in - поддерживает, delivery_only - не поддерживает, dark_kitchen - не поддерживает, pickup_only - поддерживает
func (b *Branch) SupportsPickup() bool {
	return b.BranchType == "dine_in" || b.BranchType == "pickup_only"
}

// SupportsDineIn проверяет, поддерживает ли филиал прием гостей в зале
// dine_in - поддерживает (в зале можно покушать), остальные - не поддерживают
func (b *Branch) SupportsDineIn() bool {
	return b.BranchType == "dine_in"
}

// AcceptsPayment проверяет, принимает ли филиал указанный способ оплаты
func (b *Branch) AcceptsPayment(paymentMethod string) bool {
	if len(b.AcceptedPayments) == 0 {
		return true // Если не указано, принимаем все методы
	}
	
	var acceptedPayments []string
	if err := json.Unmarshal(b.AcceptedPayments, &acceptedPayments); err != nil {
		return true // При ошибке парсинга принимаем все методы
	}
	
	for _, method := range acceptedPayments {
		if method == paymentMethod {
			return true
		}
	}
	
	return false
}

// IsOpen проверяет, открыт ли филиал в данный момент
// Проверка в порядке приоритета:
// 1. is_active == false → закрыт навсегда (снесли филиал)
// 2. is_temporary_closed == true → закрыт экстренно
// 3. сегодня в closed_dates → плановый выходной/праздник
// 4. смотрим schedule + timezone → открыт/закрыт по расписанию
func (b *Branch) IsOpen() (bool, string) {
	// 1. Проверка is_active
	if !b.IsActive {
		return false, "филиал закрыт навсегда"
	}

	// 2. Проверка экстренного закрытия
	if b.IsTemporaryClosed {
		reason := b.TemporaryClosedReason
		if reason == "" {
			reason = "экстренное закрытие"
		}
		if b.TemporaryClosedUntil != nil && time.Now().After(*b.TemporaryClosedUntil) {
			// Время закрытия истекло, но флаг не сброшен - считаем открытым
			// (нужно обновить флаг через API)
			return true, ""
		}
		return false, reason
	}

	// 3. Проверка плановых выходных
	if len(b.ClosedDates) > 0 {
		var closedDates []string
		if err := json.Unmarshal(b.ClosedDates, &closedDates); err == nil {
			today := time.Now().Format("2006-01-02")
			for _, date := range closedDates {
				if date == today {
					return false, "плановый выходной/праздник"
				}
			}
		}
	}

	// 4. Проверка расписания
	if len(b.Schedule) == 0 {
		// Нет расписания - считаем открытым
		return true, ""
	}

	// Парсим расписание
	var schedule []DaySchedule
	if err := json.Unmarshal(b.Schedule, &schedule); err != nil {
		// Ошибка парсинга - считаем открытым
		return true, ""
	}

	// Получаем текущий день недели в часовом поясе филиала
	loc, err := time.LoadLocation(b.Timezone)
	if err != nil {
		loc = time.UTC // Fallback на UTC
	}
	now := time.Now().In(loc)
	
	dayNames := map[time.Weekday]string{
		time.Monday:    "mon",
		time.Tuesday:   "tue",
		time.Wednesday: "wed",
		time.Thursday:  "thu",
		time.Friday:    "fri",
		time.Saturday:  "sat",
		time.Sunday:    "sun",
	}
	
	currentDay := dayNames[now.Weekday()]
	
	// Ищем расписание для текущего дня
	for _, day := range schedule {
		if day.Day == currentDay {
			if !day.IsOpen {
				return false, "выходной день"
			}
			
			// Если круглосуточно
			if day.Is24H {
				return true, ""
			}
			
			// Проверяем время работы
			if day.Open == "" || day.Close == "" {
				return true, "" // Нет времени - считаем открытым
			}
			
			// Парсим время открытия и закрытия
			openTime, err := time.Parse("15:04", day.Open)
			if err != nil {
				return true, ""
			}
			closeTime, err := time.Parse("15:04", day.Close)
			if err != nil {
				return true, ""
			}
			
			// Создаем время с текущей датой
			openToday := time.Date(now.Year(), now.Month(), now.Day(), openTime.Hour(), openTime.Minute(), 0, 0, loc)
			closeToday := time.Date(now.Year(), now.Month(), now.Day(), closeTime.Hour(), closeTime.Minute(), 0, 0, loc)
			
			// Если время закрытия меньше времени открытия, значит закрытие на следующий день
			if closeToday.Before(openToday) {
				closeToday = closeToday.Add(24 * time.Hour)
			}
			
			// Проверяем, находимся ли мы в рабочем времени
			if now.Before(openToday) || now.After(closeToday) {
				return false, "вне рабочего времени"
			}
			
			// Проверяем перерывы
			for _, br := range day.Breaks {
				breakStart, err := time.Parse("15:04", br.StartTime)
				if err != nil {
					continue
				}
				breakEnd, err := time.Parse("15:04", br.EndTime)
				if err != nil {
					continue
				}
				
				breakStartToday := time.Date(now.Year(), now.Month(), now.Day(), breakStart.Hour(), breakStart.Minute(), 0, 0, loc)
				breakEndToday := time.Date(now.Year(), now.Month(), now.Day(), breakEnd.Hour(), breakEnd.Minute(), 0, 0, loc)
				
				if now.After(breakStartToday) && now.Before(breakEndToday) {
					return false, "перерыв"
				}
			}
			
			return true, ""
		}
	}
	
	// День не найден в расписании - считаем открытым
	return true, ""
}

