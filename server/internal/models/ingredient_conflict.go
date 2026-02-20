package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// JSONArrayString хранит в БД JSON-массив как строку; в API принимает и отдаёт массив строк.
type JSONArrayString string

func (s *JSONArrayString) UnmarshalJSON(data []byte) error {
	var arr []string
	if err := json.Unmarshal(data, &arr); err != nil {
		var single string
		if err2 := json.Unmarshal(data, &single); err2 == nil {
			*s = JSONArrayString(single)
			return nil
		}
		return err
	}
	b, _ := json.Marshal(arr)
	*s = JSONArrayString(b)
	return nil
}

func (s JSONArrayString) MarshalJSON() ([]byte, error) {
	if s == "" {
		return []byte("[]"), nil
	}
	return []byte(s), nil
}

// IngredientConflict задаёт правило несовместимости двух ингредиентов.
// Создаётся технологом. Используется при сборке кастомной пиццы и валидации заказов.
//
// Примеры:
//   - Морепродукты + Молочный соус → severity: "block"   → "Риск токсинов"
//   - Острый перец + Детские блюда → severity: "warning" → "Не рекомендуется"
type IngredientConflict struct {
	ID string `json:"id" gorm:"type:uuid;primaryKey"`

	// Первый ингредиент
	NomenclatureAID string            `json:"nomenclature_a_id" gorm:"type:uuid;not null;index"`
	NomenclatureA   *NomenclatureItem `json:"nomenclature_a,omitempty" gorm:"foreignKey:NomenclatureAID"`

	// Второй ингредиент (связь двусторонняя — проверяем оба порядка)
	NomenclatureBID string            `json:"nomenclature_b_id" gorm:"type:uuid;not null;index"`
	NomenclatureB   *NomenclatureItem `json:"nomenclature_b,omitempty" gorm:"foreignKey:NomenclatureBID"`

	// Серьёзность:
	//   "block"   — нельзя добавить второй ингредиент если первый уже выбран
	//   "warning" — можно, но показываем предупреждение
	Severity string `json:"severity" gorm:"type:varchar(20);not null;default:'block'"`

	// Причина (показывается клиенту / оператору)
	Reason string `json:"reason" gorm:"type:text"`

	// Кто создал
	CreatedBy string `json:"created_by" gorm:"type:varchar(255)"`
	IsActive  bool   `json:"is_active" gorm:"default:true"`

	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
}

func (IngredientConflict) TableName() string { return "ingredient_conflicts" }

func (ic *IngredientConflict) BeforeCreate(tx *gorm.DB) error {
	if ic.ID == "" {
		ic.ID = uuid.New().String()
	}
	return nil
}

// CustomPizzaIngredient — ингредиент доступный для сборки кастомной пиццы.
// Технолог разрешает конкретные номенклатурные позиции и задаёт цену за порцию.
type CustomPizzaIngredient struct {
	ID string `json:"id" gorm:"type:uuid;primaryKey"`
	// Уникальность по паре (nomenclature_id, ui_category): одна номенклатура может
	// быть добавлена в пул несколько раз с разной категорией (напр. тесто тонкое и классическое).
	NomenclatureID string            `json:"nomenclature_id" gorm:"type:uuid;not null;uniqueIndex:idx_pizza_pool_nom_cat"`
	Nomenclature   *NomenclatureItem `json:"nomenclature,omitempty" gorm:"foreignKey:NomenclatureID"`

	// Цена за одну порцию ингредиента в заказе (в рублях)
	Price int `json:"price" gorm:"not null;default:0"`

	// Количество в граммах для одной порции (для списания со склада)
	PortionGrams float64 `json:"portion_grams" gorm:"type:decimal(10,2);default:30"`

	// Категория для группировки в UI: "sauce", "cheese", "meat", "vegetable", "extra", "crust_thin", "crust_classic"
	UICategory string `json:"ui_category" gorm:"type:varchar(50);default:'extra';uniqueIndex:idx_pizza_pool_nom_cat"`

	// Порядок отображения
	SortOrder int  `json:"sort_order" gorm:"default:0"`
	IsActive  bool `json:"is_active" gorm:"default:true"`

	// Настройки для меню «Своя пицца» (Менеджер меню)
	MarginPercent int             `json:"margin_percent" gorm:"default:30"`                // Наценка % (для отображения и пересчёта цены)
	ImageURL      string          `json:"image_url" gorm:"type:varchar(500)"`              // Фото ингредиента в сборщике
	StationIDs    JSONArrayString `json:"station_ids" gorm:"column:station_ids;type:text"` // JSON-массив UUID станций, на которые падает ингредиент

	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
}

func (CustomPizzaIngredient) TableName() string { return "custom_pizza_ingredients" }

func (cpi *CustomPizzaIngredient) BeforeCreate(tx *gorm.DB) error {
	if cpi.ID == "" {
		cpi.ID = uuid.New().String()
	}
	return nil
}
