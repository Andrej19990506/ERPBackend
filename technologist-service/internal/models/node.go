package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RecipeNode представляет узел в иерархической структуре папок для рецептов
type RecipeNode struct {
	ID          string    `json:"id" gorm:"type:uuid;primaryKey"`
	Name        string    `json:"name" gorm:"type:varchar(255);not null"`
	ParentID    *string   `json:"parent_id" gorm:"type:uuid;index"` // NULL для корневого уровня
	IsFolder    bool      `json:"is_folder" gorm:"default:false;index"` // true для папки, false для рецепта
	RecipeID    *string   `json:"recipe_id" gorm:"type:uuid;index"` // NULL для папок, UUID рецепта для узлов-рецептов
	Recipe      *Recipe   `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"` // Связь с рецептом
	GridCol     *int      `json:"grid_col" gorm:"type:integer;default:0"` // Позиция в сетке (колонка)
	GridRow     *int      `json:"grid_row" gorm:"type:integer;default:0"` // Позиция в сетке (строка)
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt   gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
	
	// Virtual fields
	Parent      *RecipeNode   `json:"parent,omitempty" gorm:"foreignKey:ParentID"`
	Children    []RecipeNode  `json:"children,omitempty" gorm:"foreignKey:ParentID"`
	ChildrenCount int         `json:"children_count" gorm:"-"` // Количество дочерних элементов
}

// TableName указывает имя таблицы
func (RecipeNode) TableName() string {
	return "recipe_nodes"
}

// BeforeCreate генерирует UUID
func (rn *RecipeNode) BeforeCreate(tx *gorm.DB) error {
	if rn.ID == "" {
		rn.ID = uuid.New().String()
	}
	return nil
}

