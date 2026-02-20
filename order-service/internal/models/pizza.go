package models

import (
	"sync"
	"time"
)

var (
	// Мьютексы для защиты глобальных мап от concurrent access
	pizzasMu sync.RWMutex
	setsMu   sync.RWMutex
	extrasMu sync.RWMutex
)

// Доступные пиццы (загружаются динамически из БД через MenuService.LoadMenu())
var AvailablePizzas = make(map[string]Pizza)

// Допы (загружаются динамически из БД через MenuService.LoadMenu())
var AvailableExtras = make(map[string]Extra)

// Наборы пицц (загружаются динамически из БД через MenuService.LoadMenu())
var AvailableSets = make(map[string]PizzaSet)

type Pizza struct {
	Name              string          `json:"name"`
	Description       string          `json:"description"`
	Price             int             `json:"price"`
	Ingredients       []string        `json:"ingredients"`
	IngredientAmounts map[string]int  `json:"ingredient_amounts,omitempty"` // Дозировка ингредиентов в граммах
	ImageURL          string          `json:"image_url"`
	IsAvailable       bool            `json:"is_available"`
	IsCustom          bool            `json:"is_custom"` // Флаг для "Своя пицца"
}

type PizzaSet struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Price       int         `json:"price"`
	Items       []PizzaItem `json:"items"` // Items in the set
	ImageURL    string      `json:"image_url"`
	IsAvailable bool        `json:"is_available"`
}

type Extra struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Price       int    `json:"price"`
	ImageURL    string `json:"image_url"`
	IsAvailable bool   `json:"is_available"`
}

// PizzaItem представляет одну позицию в заказе (пиццу или элемент набора)
type PizzaItem struct {
	PizzaName          string            `json:"pizza_name"`
	Quantity           int               `json:"quantity"`
	Price              int               `json:"price"` // Общая цена за единицу (пицца + допы)
	PizzaPrice         int               `json:"pizza_price,omitempty"` // Цена пиццы без допов (за единицу)
	ExtrasPrice        int               `json:"extras_price,omitempty"` // Цена допов (за единицу)
	Ingredients        []string          `json:"ingredients,omitempty"`
	Extras             []string          `json:"extras,omitempty"`
	ExcludeIngredients []string          `json:"exclude_ingredients,omitempty"` // Что НЕ класть (минусы от клиента)
	IngredientAmounts  map[string]int     `json:"ingredient_amounts,omitempty"`  // Дозировка ингредиентов в граммах
	SetName            string            `json:"set_name,omitempty"`            // Название набора, если это элемент набора
	IsSetItem          bool              `json:"is_set_item,omitempty"`        // Флаг что это элемент набора
	IsProcessed        *bool             `json:"is_processed,omitempty"`     // Готова ли эта позиция на предыдущей станции (true = готова, false/null = не готова)
	// Размер и тесто
	Size               string            `json:"size,omitempty"`   // e.g. "30", "35"
	Crust              string            `json:"crust,omitempty"`  // e.g. "thin", "thick", "standard"
	// Комментарий повару (от кастомной пиццы или комбо)
	KitchenComment     string            `json:"kitchen_comment,omitempty"`
	// Комбо-пицца (половинки)
	IsCombo            bool              `json:"is_combo,omitempty"`    // Это комбо из двух половин?
	ComboHalves        []string          `json:"combo_halves,omitempty"` // [ПиццаA, ПиццаB]
	// Комбо: настройки каждой половинки (для KDS)
	ComboHalf1Extras             []string `json:"combo_half1_extras,omitempty"`
	ComboHalf1ExcludeIngredients []string `json:"combo_half1_exclude_ingredients,omitempty"`
	ComboHalf2Extras             []string `json:"combo_half2_extras,omitempty"`
	ComboHalf2ExcludeIngredients []string `json:"combo_half2_exclude_ingredients,omitempty"` // Убрать с правой половины
	// Кастомная пицца (своя)
	IsCustom           bool     `json:"is_custom,omitempty"`            // Своя пицца?
	CustomIngredients  []string `json:"custom_ingredients,omitempty"`   // Выбранные ингредиенты
}

// GetPizza безопасно получает пиццу по имени (с RLock)
func GetPizza(name string) (Pizza, bool) {
	pizzasMu.RLock()
	defer pizzasMu.RUnlock()
	pizza, ok := AvailablePizzas[name]
	return pizza, ok
}

// GetSet безопасно получает набор по имени (с RLock)
func GetSet(name string) (PizzaSet, bool) {
	setsMu.RLock()
	defer setsMu.RUnlock()
	set, ok := AvailableSets[name]
	return set, ok
}

// GetExtra безопасно получает доп по имени (с RLock)
func GetExtra(name string) (Extra, bool) {
	extrasMu.RLock()
	defer extrasMu.RUnlock()
	extra, ok := AvailableExtras[name]
	return extra, ok
}

// PizzaOrder представляет заказ пиццы
type PizzaOrder struct {
	ID          string      `json:"id"`
	DisplayID   string      `json:"display_id"`
	CustomerID  int         `json:"customer_id,omitempty"`
	Items       []PizzaItem `json:"items"` // Может быть набор или отдельные пиццы
	IsSet       bool        `json:"is_set"` // Набор или отдельные пиццы
	SetName     string      `json:"set_name,omitempty"` // Название набора если is_set=true
	TotalPrice  int         `json:"total_price"`
	CreatedAt   time.Time   `json:"created_at"`
	Status      string      `json:"status"` // "pending", "preparing", "ready", "delivered"
	
	// Информация для курьеров
	CustomerFirstName string `json:"customer_first_name,omitempty"` // Имя клиента
	CustomerLastName  string `json:"customer_last_name,omitempty"`  // Фамилия клиента
	DeliveryAddress    string `json:"delivery_address,omitempty"`    // Адрес доставки
	CustomerPhone      string `json:"customer_phone,omitempty"`      // Телефон клиента
	CallBeforeMinutes  int    `json:"call_before_minutes,omitempty"` // Позвонить за N минут до доставки
	PaymentMethod      string `json:"payment_method,omitempty"`      // CASH, CARD_ONLINE, CRYPTO
	IsPickup           bool   `json:"is_pickup"`                     // Самовывоз
	PickupLocationID   string `json:"pickup_location_id,omitempty"`  // ID филиала для самовывоза
	
	// Информация для админов
	DiscountAmount    int    `json:"discount_amount,omitempty"`    // Сумма скидки
	DiscountPercent   int    `json:"discount_percent,omitempty"`   // Процент скидки
	FinalPrice        int    `json:"final_price,omitempty"`        // Итоговая цена со скидкой
	Notes             string `json:"notes,omitempty"`               // Дополнительные заметки
	
	// Capacity-Based Slot Scheduling
	TargetSlotID      string    `json:"target_slot_id,omitempty"`     // ID временного слота
	TargetSlotStartTime time.Time `json:"target_slot_start_time,omitempty"` // Время начала слота (UTC, RFC3339)
	VisibleAt         time.Time `json:"visible_at,omitempty"`         // Время, когда заказ должен появиться на планшете (UTC, RFC3339)

	// Филиал: для разбивки очередей по филиалам (erp:orders:active:{branch_id})
	BranchID string `json:"branch_id,omitempty"`

	// Станции кухни
	CanWork           bool      `json:"can_work,omitempty"`           // Виртуальное поле: может ли станция работать с этим заказом
}

// GetAllPizzas безопасно возвращает копию всех пицц (для итерации)
func GetAllPizzas() map[string]Pizza {
	pizzasMu.RLock()
	defer pizzasMu.RUnlock()
	result := make(map[string]Pizza, len(AvailablePizzas))
	for k, v := range AvailablePizzas {
		result[k] = v
	}
	return result
}

// GetAllSets безопасно возвращает копию всех наборов (для итерации)
func GetAllSets() map[string]PizzaSet {
	setsMu.RLock()
	defer setsMu.RUnlock()
	result := make(map[string]PizzaSet, len(AvailableSets))
	for k, v := range AvailableSets {
		result[k] = v
	}
	return result
}

// GetAllExtras безопасно возвращает копию всех допов (для итерации)
func GetAllExtras() map[string]Extra {
	extrasMu.RLock()
	defer extrasMu.RUnlock()
	result := make(map[string]Extra, len(AvailableExtras))
	for k, v := range AvailableExtras {
		result[k] = v
	}
	return result
}

