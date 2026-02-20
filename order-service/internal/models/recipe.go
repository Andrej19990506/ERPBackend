package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Recipe представляет рецепт блюда
type Recipe struct {
	ID             string         `json:"id" gorm:"type:uuid;primaryKey"`
	Name           string         `json:"name" gorm:"type:varchar(255);not null"`
	Description    string         `json:"description" gorm:"type:text"`
	MenuItemID     *string        `json:"menu_item_id" gorm:"type:uuid;index"` // Связь с позицией меню
	StationIDs     string         `json:"station_ids" gorm:"type:text"` // JSON массив ID станций, через которые проходит блюдо (обязательно, например: ["station-uuid-1", "station-uuid-2"])
	PortionSize    float64        `json:"portion_size" gorm:"type:decimal(10,2);default:1"` // Количество порций
	Unit           string         `json:"unit" gorm:"type:varchar(20);default:'pcs'"` // Единица измерения порции
	IsSemiFinished bool           `json:"is_semi_finished" gorm:"default:false"` // Флаг полуфабриката
	IsActive       bool           `json:"is_active" gorm:"default:true"`
	// Конструктор «Своя пицца»: одна запись-шаблон без полного состава ингредиентов
	IsCustomBuilder bool   `json:"is_custom_builder" gorm:"default:false"`
	BasePrice       int    `json:"base_price" gorm:"default:0"`           // Базовая цена основы (тесто+соус) в рублях
	BuilderConfig   string `json:"builder_config" gorm:"type:text"`       // JSON: size_options, dough_options, min_toppings, max_toppings
	// Recipe Book fields (Frontend Knowledge Base)
	InstructionText string        `json:"instruction_text" gorm:"type:text"` // Пошаговая инструкция в Markdown
	VideoURL        string        `json:"video_url" gorm:"type:text"` // Ссылка на видео в S3
	PhotoURLs       string        `json:"photo_urls" gorm:"type:jsonb"` // JSONB массив ссылок на фото в S3 (оптимизировано для индексации)
	CreatedAt      time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`

	// Relations
	Ingredients []RecipeIngredient `json:"ingredients" gorm:"foreignKey:RecipeID"`
}

// TableName указывает имя таблицы
func (Recipe) TableName() string {
	return "recipes"
}

// BeforeCreate генерирует UUID
func (r *Recipe) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}
	return nil
}

// GetStationIDs возвращает массив ID станций из JSON строки
func (r *Recipe) GetStationIDs() ([]string, error) {
	if r.StationIDs == "" {
		return []string{}, nil
	}
	var stationIDs []string
	if err := json.Unmarshal([]byte(r.StationIDs), &stationIDs); err != nil {
		return nil, err
	}
	return stationIDs, nil
}

// SetStationIDs устанавливает массив ID станций в JSON строку
func (r *Recipe) SetStationIDs(stationIDs []string) error {
	if len(stationIDs) == 0 {
		r.StationIDs = "[]"
		return nil
	}
	data, err := json.Marshal(stationIDs)
	if err != nil {
		return err
	}
	r.StationIDs = string(data)
	return nil
}

// RecipeIngredient представляет ингредиент в рецепте (BOM - Bill of Materials)
type RecipeIngredient struct {
	ID                string    `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID          string    `json:"recipe_id" gorm:"type:uuid;not null;index"`
	VariantID         *string   `json:"variant_id" gorm:"type:uuid;index"` // NULL = базовые ингредиенты рецепта, UUID = ингредиенты варианта
	NomenclatureID    *string   `json:"nomenclature_id" gorm:"type:uuid;index"` // NULL если это вложенный рецепт
	IngredientRecipeID *string  `json:"ingredient_recipe_id" gorm:"type:uuid;index"` // NULL если это сырье, UUID рецепта если это полуфабрикат
	
	// Количества (ВСЕГДА в базовых единицах: g, ml, pcs)
	GrossQuantity     float64    `json:"gross_quantity" gorm:"type:decimal(15,6)"` // Количество брутто (до обработки/потерь)
	NetQuantity       float64    `json:"net_quantity" gorm:"type:decimal(15,6);not null"` // Количество нетто (после обработки/потерь)
	Quantity          float64    `json:"quantity" gorm:"-"` // Алиас для API: при сохранении копируется в Gross/Net, при отдаче — из gross_quantity
	Unit              string     `json:"unit" gorm:"type:varchar(20);not null;default:'g'"` // Единица измерения (базовая: g, ml, pcs)
	
	// Учет потерь
	WastePercentage   float64    `json:"waste_percentage" gorm:"type:decimal(5,2);default:0.00"` // Процент потерь: (брутто - нетто) / брутто * 100
	
	// Иерархия и сортировка
	NestingLevel      int        `json:"nesting_level" gorm:"type:integer;default:0;index"` // 0=прямой ингредиент, 1=ингредиент полуфабриката
	SortOrder         int        `json:"sort_order" gorm:"type:integer;default:0;index"` // Порядок сортировки
	
	// Метаданные
	ProcessingNotes   string     `json:"processing_notes" gorm:"type:text"` // Примечания по обработке (очистка, нарезка и т.п.)
	IsOptional        bool       `json:"is_optional" gorm:"default:false"` // Опциональный ингредиент
	CreatedAt         time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt         time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

// TableName указывает имя таблицы
func (RecipeIngredient) TableName() string {
	return "recipe_ingredients"
}

// BeforeCreate генерирует UUID и синхронизирует quantity -> gross_quantity/net_quantity для совместимости с API
func (ri *RecipeIngredient) BeforeCreate(tx *gorm.DB) error {
	if ri.ID == "" {
		ri.ID = uuid.New().String()
	}
	// Если клиент прислал "quantity", а gross_quantity/net_quantity не заданы — копируем
	if ri.Quantity > 0 && ri.GrossQuantity == 0 && ri.NetQuantity == 0 {
		ri.GrossQuantity = ri.Quantity
		ri.NetQuantity = ri.Quantity
	}
	return nil
}

// AfterFind заполняет quantity для ответа API (фронт ожидает quantity)
func (ri *RecipeIngredient) AfterFind(tx *gorm.DB) error {
	if ri.GrossQuantity > 0 {
		ri.Quantity = ri.GrossQuantity
	} else if ri.NetQuantity > 0 {
		ri.Quantity = ri.NetQuantity
	}
	return nil
}

