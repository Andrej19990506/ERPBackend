package models

// WorkingHours представляет расписание работы филиала
// Формат: массив дней недели с расписанием
type WorkingHours []DaySchedule

// DaySchedule представляет расписание на один день
type DaySchedule struct {
	Day     string   `json:"day"`                // День недели: "mon", "tue", "wed", "thu", "fri", "sat", "sun"
	Is24H   bool     `json:"is_24h"`            // Круглосуточный режим работы
	Open    string   `json:"open,omitempty"`    // Время открытия (HH:MM), например "09:00" (если не круглосуточно)
	Close   string   `json:"close,omitempty"`   // Время закрытия (HH:MM), например "22:00" (если не круглосуточно)
	IsOpen  bool     `json:"is_open"`           // Открыт ли филиал в этот день
	Breaks  []Break  `json:"breaks,omitempty"`  // Перерывы в работе
}

// Break представляет перерыв в работе
type Break struct {
	StartTime string `json:"start_time"` // Начало перерыва (HH:MM)
	EndTime   string `json:"end_time"`   // Конец перерыва (HH:MM)
}

// GetDaySchedule возвращает расписание для конкретного дня недели
func (wh WorkingHours) GetDaySchedule(day string) *DaySchedule {
	for i := range wh {
		if wh[i].Day == day {
			return &wh[i]
		}
	}
	return nil
}

// IsOpenNow проверяет, открыт ли филиал в данный момент (требует timezone)
// func (wh WorkingHours) IsOpenNow(timezone string) bool {
// 	// Реализация проверки текущего времени с учетом часового пояса
// }
