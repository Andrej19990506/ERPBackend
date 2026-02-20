package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ProductVariant описывает конкретный вариант блюда: комбинация размера + теста + цены.
// Привязан к Recipe (одно блюдо → несколько вариантов).
// Пример: "Пицца 30 см / Тонкое — 469 ₽"
type ProductVariant struct {
	ID       string `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID string `json:"recipe_id" gorm:"type:uuid;not null;index"`

	// Размер (опционально — только для блюд с несколькими размерами)
	SizeValue string `json:"size_value" gorm:"type:varchar(50)"`  // "25", "30", "35", "single" и т.д.
	SizeLabel string `json:"size_label" gorm:"type:varchar(100)"` // "25 см", "Стандарт"
	SizeName  string `json:"size_name" gorm:"type:varchar(100)"`  // "Маленькая", "Средняя", "Большая"

	// Тесто (опционально — только для пицц / хлебных изделий)
	CrustType  string `json:"crust_type" gorm:"type:varchar(50)"`   // "thin", "classic", "thick", "none"
	CrustLabel string `json:"crust_label" gorm:"type:varchar(100)"` // "Тонкое", "Классическое", "Толстое"

	// Цена этого варианта
	Price int `json:"price" gorm:"not null;default:0"`

	// Порядок отображения и активность
	SortOrder int  `json:"sort_order" gorm:"default:0"`
	IsDefault bool `json:"is_default" gorm:"default:false"`
	IsActive  bool `json:"is_active" gorm:"default:true"`

	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`

	// Relations
	Recipe *Recipe `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"`
}

func (ProductVariant) TableName() string { return "product_variants" }

func (pv *ProductVariant) BeforeCreate(tx *gorm.DB) error {
	if pv.ID == "" {
		pv.ID = uuid.New().String()
	}
	return nil
}

// RecipeExtra — привязка конкретного допа к конкретному рецепту.
// Позволяет задать: какие допы разрешены для этого блюда.
// Если записей нет — показываем глобальные допы (обратная совместимость).
type RecipeExtra struct {
	ID        string    `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID  string    `json:"recipe_id" gorm:"type:uuid;not null;index"`
	ExtraID   uint      `json:"extra_id" gorm:"not null;index"`
	IsDefault bool      `json:"is_default" gorm:"default:false"` // Добавляется автоматически без выбора
	SortOrder int       `json:"sort_order" gorm:"default:0"`
	IsActive  bool      `json:"is_active" gorm:"default:true"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime"`

	// Relations
	Recipe *Recipe  `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"`
	Extra  *ExtraDB `json:"extra,omitempty" gorm:"foreignKey:ExtraID"`
}

func (RecipeExtra) TableName() string { return "recipe_extras" }

func (re *RecipeExtra) BeforeCreate(tx *gorm.DB) error {
	if re.ID == "" {
		re.ID = uuid.New().String()
	}
	return nil
}
