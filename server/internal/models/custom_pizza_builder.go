package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BuilderConfig — настройки конструктора «Своя пицца» (размеры, тесто, лимиты).
// Хранится в Recipe.BuilderConfig как JSON.
type BuilderConfig struct {
	SizeOptions  []BuilderSizeOption  `json:"size_options,omitempty"`  // Варианты размера (26 см, 32 см и т.д.)
	DoughOptions []BuilderDoughOption `json:"dough_options,omitempty"` // Тонкое, классическое, толстое
	MinToppings  int                  `json:"min_toppings"`            // Минимум топпингов (обычно 0)
	MaxToppings  int                  `json:"max_toppings"`            // Максимум (например 12), 0 = без лимита
}

// BuilderSizeOption — один вариант размера основы.
type BuilderSizeOption struct {
	ID    string `json:"id"`    // Уникальный ключ (e.g. "26")
	Label string `json:"label"` // "26 см"
	Price int    `json:"price"` // Базовая цена в рублях (тесто + соус)
}

// BuilderDoughOption — один вариант теста.
type BuilderDoughOption struct {
	ID    string `json:"id"`    // "thin", "classic", "thick"
	Label string `json:"label"` // "Тонкое", "Классическое"
}

// ModifierGroup — группа модификаторов в конструкторе (Мясные, Овощи, Сыры, Соусы).
// К рецепту-конструктору крепится через RecipeModifierGroup.
type ModifierGroup struct {
	ID              string         `json:"id" gorm:"type:uuid;primaryKey"`
	Name            string         `json:"name" gorm:"type:varchar(100);not null"`
	MinSelect       int            `json:"min_select" gorm:"default:0"`    // Минимум выбора в группе (0 = не обязательно)
	MaxSelect       *int           `json:"max_select" gorm:"default:null"` // NULL = без лимита
	SortOrder       int            `json:"sort_order" gorm:"default:0"`
	MultipleAllowed bool           `json:"multiple_allowed" gorm:"default:true"` // Можно ли брать несколько порций одного
	IsActive        bool           `json:"is_active" gorm:"default:true"`
	CreatedAt       time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt       gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`

	Modifiers []Modifier `json:"modifiers,omitempty" gorm:"foreignKey:ModifierGroupID"`
}

func (ModifierGroup) TableName() string { return "modifier_groups" }

func (g *ModifierGroup) BeforeCreate(tx *gorm.DB) error {
	if g.ID == "" {
		g.ID = uuid.New().String()
	}
	return nil
}

// Modifier — один топпинг внутри группы (ссылка на номенклатуру + цена и вес за порцию).
type Modifier struct {
	ID              string            `json:"id" gorm:"type:uuid;primaryKey"`
	ModifierGroupID string            `json:"modifier_group_id" gorm:"type:uuid;not null;index"`
	ModifierGroup   *ModifierGroup    `json:"modifier_group,omitempty" gorm:"foreignKey:ModifierGroupID"`
	NomenclatureID  string            `json:"nomenclature_id" gorm:"type:uuid;not null;index"`
	Nomenclature    *NomenclatureItem `json:"nomenclature,omitempty" gorm:"foreignKey:NomenclatureID"`

	DisplayName     string         `json:"display_name" gorm:"type:varchar(255)"` // Переопределение названия; пусто = из номенклатуры
	DefaultQuantity int            `json:"default_quantity" gorm:"default:0"`
	PriceDelta      int            `json:"price_delta" gorm:"not null;default:0"`            // Наценка за порцию в рублях (+80, +120)
	WeightGrams     float64        `json:"weight_grams" gorm:"type:decimal(10,2);default:0"` // Вес порции для списания и KDS
	ImageURL        string         `json:"image_url" gorm:"type:varchar(500)"`
	SortOrder       int            `json:"sort_order" gorm:"default:0"`
	IsActive        bool           `json:"is_active" gorm:"default:true"`
	CreatedAt       time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt       gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
}

func (Modifier) TableName() string { return "modifiers" }

func (m *Modifier) BeforeCreate(tx *gorm.DB) error {
	if m.ID == "" {
		m.ID = uuid.New().String()
	}
	return nil
}

// RecipeModifierGroup — связь рецепта-конструктора с группами модификаторов.
// Один рецепт (is_custom_builder=true) → несколько групп в заданном порядке.
type RecipeModifierGroup struct {
	ID              string    `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID        string    `json:"recipe_id" gorm:"type:uuid;not null;index:idx_recipe_modifier_recipe"`
	ModifierGroupID string    `json:"modifier_group_id" gorm:"type:uuid;not null;index:idx_recipe_modifier_group"`
	SortOrder       int       `json:"sort_order" gorm:"default:0"`
	CreatedAt       time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time `json:"updated_at" gorm:"autoUpdateTime"`

	Recipe        *Recipe        `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"`
	ModifierGroup *ModifierGroup `json:"modifier_group,omitempty" gorm:"foreignKey:ModifierGroupID"`
}

func (RecipeModifierGroup) TableName() string { return "recipe_modifier_groups" }

func (r *RecipeModifierGroup) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}
	return nil
}

// ParseBuilderConfig возвращает распарсенный BuilderConfig из JSON-строки рецепта.
func ParseBuilderConfig(raw string) (BuilderConfig, error) {
	var c BuilderConfig
	if raw == "" {
		return c, nil
	}
	err := json.Unmarshal([]byte(raw), &c)
	return c, err
}
