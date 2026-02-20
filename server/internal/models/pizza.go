package models

import (
	"sync"
	"time"
)

var (
	// Мьютексы для защиты глобальных мап от concurrent access
	// Критично для Pub/Sub обновлений и высоких нагрузок (50k+ RPS)
	pizzasMu sync.RWMutex
	setsMu   sync.RWMutex
	extrasMu sync.RWMutex
)

// Доступные пиццы (загружаются динамически из БД через MenuService.LoadMenu())
// Инициализируется пустой мапой, данные заполняются при старте сервера
var AvailablePizzas = make(map[string]Pizza)

// Допы (загружаются динамически из БД через MenuService.LoadMenu())
// Инициализируется пустой мапой, данные заполняются при старте сервера
var AvailableExtras = make(map[string]Extra)

// Наборы пицц (загружаются динамически из БД через MenuService.LoadMenu())
// Инициализируется пустой мапой, данные заполняются при старте сервера
var AvailableSets = make(map[string]PizzaSet)

type PizzaSet struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Pizzas      []string `json:"pizzas"`
	Price       int      `json:"price"` // Общая цена набора
}

type Pizza struct {
	Name              string         `json:"name"`
	Price             int            `json:"price"`                      // в рублях
	Ingredients       []string       `json:"ingredients"`                // Старые ингредиенты из PizzaRecipe (для обратной совместимости)
	IngredientAmounts map[string]int `json:"ingredient_amounts"`         // Дозировка ингредиентов в граммах
	IngredientNames   []string       `json:"ingredient_names,omitempty"` // Названия ингредиентов из номенклатуры (только неопциональные)
	ImageURL          string         `json:"image_url,omitempty"`        // URL фото блюда
	Description       string         `json:"description,omitempty"`      // Описание блюда
	Composition       string         `json:"composition,omitempty"`      // Состав (юридический текст)
	WeightGrams       float64        `json:"weight_grams,omitempty"`     // Вес порции в граммах
	// КБЖУ на порцию и на 100г (авто-расчёт из ингредиентов)
	CaloriesTotal   float64 `json:"calories_total,omitempty"` // Ккал на порцию
	ProteinTotal    float64 `json:"protein_total,omitempty"`  // Белки на порцию (г)
	FatTotal        float64 `json:"fat_total,omitempty"`      // Жиры на порцию (г)
	CarbsTotal      float64 `json:"carbs_total,omitempty"`    // Углеводы на порцию (г)
	CaloriesPer100g float64 `json:"calories_per_100g,omitempty"`
	ProteinPer100g  float64 `json:"protein_per_100g,omitempty"`
	FatPer100g      float64 `json:"fat_per_100g,omitempty"`
	CarbsPer100g    float64 `json:"carbs_per_100g,omitempty"`
	// Варианты (размер + тесто + цена) — динамически из ProductVariant таблицы
	Variants []ProductVariant `json:"variants,omitempty"`
	// Опциональные ингредиенты (те что клиент может убрать)
	OptionalIngredients []string `json:"optional_ingredients,omitempty"`
	// ID рецепта (нужен фронту для запроса вариантов)
	RecipeID string `json:"recipe_id,omitempty"`
	// Разрешённые допы для этой пиццы (настраивает технолог в «Допы»). Пусто = все допы (обратная совместимость).
	AllowedExtras []string `json:"allowed_extras,omitempty"`
	// Категория для POS (Пиццы, Напитки, Закуски и т.д.) — из номенклатуры
	Category string `json:"category,omitempty"`
	// Конструктор «Своя пицца»: одна карточка в меню, клиент собирает из групп модификаторов
	IsCustomBuilder bool `json:"is_custom_builder,omitempty"`
}

type Extra struct {
	ID       uint   `json:"id,omitempty"` // ID из БД
	Name     string `json:"name"`
	Price    int    `json:"price"`               // в рублях
	ImageURL string `json:"image_url,omitempty"` // фото из номенклатуры (Публикация меню)
}

type PizzaItem struct {
	PizzaName          string         `json:"pizza_name"`
	Ingredients        []string       `json:"ingredients"`
	IngredientAmounts  map[string]int `json:"ingredient_amounts,omitempty"`  // Дозировка ингредиентов в граммах
	Extras             []string       `json:"extras,omitempty"`              // Допы (сырный бортик и т.д.)
	ExcludeIngredients []string       `json:"exclude_ingredients,omitempty"` // Что НЕ класть (для поваров)
	Quantity           int            `json:"quantity"`
	Price              int            `json:"price"`                  // Общая цена за единицу (пицца + допы)
	PizzaPrice         int            `json:"pizza_price,omitempty"`  // Цена пиццы без допов (за единицу)
	ExtrasPrice        int            `json:"extras_price,omitempty"` // Цена допов (за единицу)
	SetName            string         `json:"set_name,omitempty"`     // Название набора, если это элемент набора
	IsSetItem          bool           `json:"is_set_item,omitempty"`  // Флаг что это элемент набора
	IsProcessed        *bool          `json:"is_processed,omitempty"` // Готова ли эта позиция на предыдущей станции (true = готова, false/null = не готова)
	// Размер и тесто
	Size  string `json:"size,omitempty"`  // e.g. "30", "35"
	Crust string `json:"crust,omitempty"` // e.g. "thin", "thick", "standard"
	// Комментарий повару (от кастомной пиццы или комбо)
	KitchenComment string `json:"kitchen_comment,omitempty"`
	// Комбо-пицца (половинки)
	IsCombo     bool     `json:"is_combo,omitempty"`     // Это комбо из двух половин?
	ComboHalves []string `json:"combo_halves,omitempty"` // [ПиццаA, ПиццаB]
	// Настройки каждой половинки комбо (для KDS)
	ComboHalf1Extras             []string `json:"combo_half1_extras,omitempty"`              // Допы левой половины
	ComboHalf1ExcludeIngredients []string `json:"combo_half1_exclude_ingredients,omitempty"` // Убрать с левой половины
	ComboHalf2Extras             []string `json:"combo_half2_extras,omitempty"`              // Допы правой половины
	ComboHalf2ExcludeIngredients []string `json:"combo_half2_exclude_ingredients,omitempty"` // Убрать с правой половины
	// Кастомная пицца (своя)
	IsCustom          bool     `json:"is_custom,omitempty"`          // Своя пицца?
	CustomIngredients []string `json:"custom_ingredients,omitempty"` // Выбранные ингредиенты
}

type PizzaOrder struct {
	ID         string      `json:"id"`
	DisplayID  string      `json:"display_id"`
	CustomerID int         `json:"customer_id,omitempty"`
	Items      []PizzaItem `json:"items"`              // Может быть набор или отдельные пиццы
	IsSet      bool        `json:"is_set"`             // Набор или отдельные пиццы
	SetName    string      `json:"set_name,omitempty"` // Название набора если is_set=true
	TotalPrice int         `json:"total_price"`
	CreatedAt  time.Time   `json:"created_at"`
	Status     string      `json:"status"` // "pending", "preparing", "ready", "delivered"

	// Информация для курьеров
	CustomerFirstName string `json:"customer_first_name,omitempty"` // Имя клиента
	CustomerLastName  string `json:"customer_last_name,omitempty"`  // Фамилия клиента
	DeliveryAddress   string `json:"delivery_address,omitempty"`    // Адрес доставки
	CustomerPhone     string `json:"customer_phone,omitempty"`      // Телефон клиента
	CallBeforeMinutes int    `json:"call_before_minutes,omitempty"` // Позвонить за N минут до доставки
	PaymentMethod     string `json:"payment_method,omitempty"`      // CASH, CARD_ONLINE, CRYPTO
	IsPickup          bool   `json:"is_pickup"`                     // Самовывоз
	PickupLocationID  string `json:"pickup_location_id,omitempty"`  // ID филиала для самовывоза

	// Информация для админов
	DiscountAmount  int    `json:"discount_amount,omitempty"`  // Сумма скидки
	DiscountPercent int    `json:"discount_percent,omitempty"` // Процент скидки
	FinalPrice      int    `json:"final_price,omitempty"`      // Итоговая цена со скидкой
	Notes           string `json:"notes,omitempty"`            // Дополнительные заметки

	// Capacity-Based Slot Scheduling
	TargetSlotID        string    `json:"target_slot_id,omitempty"`         // ID временного слота
	TargetSlotStartTime time.Time `json:"target_slot_start_time,omitempty"` // Время начала слота (UTC, RFC3339)
	VisibleAt           time.Time `json:"visible_at,omitempty"`             // Время, когда заказ должен появиться на планшете (UTC, RFC3339)

	// Филиал: для разбивки очередей по филиалам (erp:orders:active:{branch_id})
	BranchID string `json:"branch_id,omitempty"`

	// Станции кухни
	CanWork bool `json:"can_work,omitempty"` // Виртуальное поле: может ли станция работать с этим заказом
}

// Потокобезопасные геттеры для чтения меню (критично для Pub/Sub и высоких нагрузок)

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

// SetPizzas атомарно заменяет мапу пицц (используется MenuService)
func SetPizzas(newPizzas map[string]Pizza) {
	pizzasMu.Lock()
	defer pizzasMu.Unlock()
	AvailablePizzas = newPizzas
}

// SetSets атомарно заменяет мапу наборов (используется MenuService)
func SetSets(newSets map[string]PizzaSet) {
	setsMu.Lock()
	defer setsMu.Unlock()
	AvailableSets = newSets
}

// SetExtras атомарно заменяет мапу допов (используется MenuService)
func SetExtras(newExtras map[string]Extra) {
	extrasMu.Lock()
	defer extrasMu.Unlock()
	AvailableExtras = newExtras
}
