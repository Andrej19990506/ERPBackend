package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RecipeVersion представляет версию рецепта для отслеживания изменений
type RecipeVersion struct {
	ID          string    `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID    string    `json:"recipe_id" gorm:"type:uuid;not null;index"`
	Version     int       `json:"version" gorm:"not null"` // Номер версии (1, 2, 3...)
	ChangedBy   string    `json:"changed_by" gorm:"type:varchar(255);not null"` // ID пользователя или имя
	ChangeReason string   `json:"change_reason" gorm:"type:text"` // Причина изменения
	RecipeData  string    `json:"recipe_data" gorm:"type:jsonb"` // JSON снимок рецепта на момент изменения
	IngredientsJSON string `json:"ingredients_json" gorm:"type:jsonb"` // JSON снимок ингредиентов
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime"`
	
	// Relations
	Recipe      *Recipe   `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"`
}

// TableName указывает имя таблицы
func (RecipeVersion) TableName() string {
	return "recipe_versions"
}

// BeforeCreate генерирует UUID
func (rv *RecipeVersion) BeforeCreate(tx *gorm.DB) error {
	if rv.ID == "" {
		rv.ID = uuid.New().String()
	}
	return nil
}

