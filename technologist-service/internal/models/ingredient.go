package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RecipeIngredient представляет ингредиент в рецепте (BOM - Bill of Materials)
type RecipeIngredient struct {
	ID                string    `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID          string    `json:"recipe_id" gorm:"type:uuid;not null;index"`
	VariantID         *string   `json:"variant_id" gorm:"type:uuid;index"` // NULL = базовые ингредиенты рецепта, UUID = ингредиенты варианта
	NomenclatureID    *string   `json:"nomenclature_id" gorm:"type:uuid;index"` // NULL если это вложенный рецепт (read-only через gRPC)
	IngredientRecipeID *string  `json:"ingredient_recipe_id" gorm:"type:uuid;index"` // NULL если это сырье, UUID рецепта если это полуфабрикат
	IngredientRecipe  *Recipe    `json:"ingredient_recipe,omitempty" gorm:"foreignKey:IngredientRecipeID"` // Связь с рецептом-полуфабрикатом
	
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
	
	// Relations
	Recipe            *Recipe    `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"`
}

// TableName указывает имя таблицы
func (RecipeIngredient) TableName() string {
	return "recipe_ingredients"
}

// BeforeCreate генерирует UUID и синхронизирует quantity -> gross_quantity/net_quantity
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

// AfterFind заполняет quantity для ответа API
func (ri *RecipeIngredient) AfterFind(tx *gorm.DB) error {
	if ri.GrossQuantity > 0 {
		ri.Quantity = ri.GrossQuantity
	} else if ri.NetQuantity > 0 {
		ri.Quantity = ri.NetQuantity
	}
	return nil
}

