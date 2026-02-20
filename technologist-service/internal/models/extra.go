package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ExtraDB - таблица допов в БД
// ВАЖНО: NomenclatureID - это внешний ID, связь с nomenclature-service через gRPC (read-only)
type ExtraDB struct {
	ID                uint    `gorm:"primaryKey" json:"id"`
	Name              string  `gorm:"uniqueIndex:name;not null" json:"name"`
	Price             int     `gorm:"not null" json:"price"` // в рублях
	PortionWeightGrams int    `gorm:"default:50;not null" json:"portion_weight_grams"` // Вес порции допа в граммах
	NomenclatureID    *string `gorm:"type:uuid;index" json:"nomenclature_id,omitempty"` // Внешний ID (nomenclature-service)
	RecipeID         *string `gorm:"type:uuid;index" json:"recipe_id,omitempty"` // Связь с рецептом для сложных допов (BOM)
	IsActive          bool    `gorm:"default:true" json:"is_active"`
	CreatedAt         int64   `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt         int64   `gorm:"autoUpdateTime" json:"updated_at"`
	
	// Relations
	Recipe        *Recipe           `gorm:"foreignKey:RecipeID" json:"recipe,omitempty"`
	// Nomenclature - через gRPC клиент (не храним в БД)
}

// TableName для правильных имен таблиц
func (ExtraDB) TableName() string {
	return "extras"
}

// PizzaExtra - таблица связи пицца-доп
type PizzaExtra struct {
	ID          uint   `gorm:"primaryKey"`
	PizzaName   string `gorm:"index:idx_pizza_extras_pizza_name;not null"`
	ExtraID     uint   `gorm:"index:idx_pizza_extras_extra_id;not null"`
	IsDefault   bool   `gorm:"default:false"` // Доп доступен по умолчанию
	DisplayOrder int   `gorm:"default:0"`     // Порядок отображения
	CreatedAt int64  `gorm:"autoCreateTime"`
	UpdatedAt   int64  `gorm:"autoUpdateTime"`
	
	// Связи
	Extra ExtraDB `gorm:"foreignKey:ExtraID;references:ID"`
}

func (PizzaExtra) TableName() string {
	return "pizza_extras"
}

// RecipeExtra — привязка конкретного допа к конкретному рецепту
type RecipeExtra struct {
	ID         string    `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID   string    `json:"recipe_id" gorm:"type:uuid;not null;index"`
	ExtraID    uint      `json:"extra_id" gorm:"not null;index"`
	IsDefault  bool      `json:"is_default" gorm:"default:false"` // Добавляется автоматически без выбора
	SortOrder  int       `json:"sort_order" gorm:"default:0"`
	IsActive   bool      `json:"is_active" gorm:"default:true"`
	CreatedAt  time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt  time.Time `json:"updated_at" gorm:"autoUpdateTime"`

	// Relations
	Recipe     *Recipe   `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"`
	Extra      *ExtraDB  `json:"extra,omitempty" gorm:"foreignKey:ExtraID"`
}

func (RecipeExtra) TableName() string { 
	return "recipe_extras" 
}

func (re *RecipeExtra) BeforeCreate(tx *gorm.DB) error {
	if re.ID == "" {
		re.ID = uuid.New().String()
	}
	return nil
}

