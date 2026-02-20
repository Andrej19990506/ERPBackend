package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TrainingMaterial представляет обучающий материал для рецепта
type TrainingMaterial struct {
	ID          string    `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID    string    `json:"recipe_id" gorm:"type:uuid;not null;index"`
	Type        string    `json:"type" gorm:"type:varchar(50);not null"` // "video", "photo", "document"
	Title       string    `json:"title" gorm:"type:varchar(255);not null"`
	Description string    `json:"description" gorm:"type:text"`
	S3URL       string    `json:"s3_url" gorm:"type:text;not null"` // URL в S3
	ThumbnailURL string   `json:"thumbnail_url" gorm:"type:text"` // Превью для видео/фото
	Order       int       `json:"order" gorm:"default:0"` // Порядок отображения
	IsActive    bool      `json:"is_active" gorm:"default:true"`
	CreatedBy   string    `json:"created_by" gorm:"type:varchar(255);not null"`
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"autoUpdateTime"`
	
	// Relations
	Recipe      *Recipe   `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"`
}

// TableName указывает имя таблицы
func (TrainingMaterial) TableName() string {
	return "training_materials"
}

// BeforeCreate генерирует UUID
func (tm *TrainingMaterial) BeforeCreate(tx *gorm.DB) error {
	if tm.ID == "" {
		tm.ID = uuid.New().String()
	}
	return nil
}

