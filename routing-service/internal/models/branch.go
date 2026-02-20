package models

import (
	"time"

	"gorm.io/gorm"
)

// Branch представляет филиал
type Branch struct {
	ID            string         `json:"id" gorm:"type:uuid;primaryKey"`
	Name          string         `json:"name" gorm:"type:varchar(255);not null"`
	Address       string         `json:"address" gorm:"type:text"`
	City          string         `json:"city" gorm:"type:varchar(100)"`
	Phone         string         `json:"phone" gorm:"type:varchar(50)"`
	Email         string         `json:"email" gorm:"type:varchar(255)"`
	Latitude      *float64       `json:"latitude" gorm:"type:decimal(10,8)"`
	Longitude     *float64       `json:"longitude" gorm:"type:decimal(11,8)"`
	BranchType    string         `json:"branch_type" gorm:"type:varchar(50);default:'dine_in'"` // Тип филиала: "dine_in", "delivery_only", "dark_kitchen"
	LegalEntityID *string        `json:"legal_entity_id" gorm:"type:uuid;index;not null"`
	IsActive      bool           `json:"is_active" gorm:"default:true"`
	CreatedAt     time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt     time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt     gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
}

// TableName указывает имя таблицы
func (Branch) TableName() string {
	return "branches"
}

// HasValidCoordinates проверяет наличие валидных координат
func (b *Branch) HasValidCoordinates() bool {
	return b.Latitude != nil && b.Longitude != nil &&
		*b.Latitude >= -90 && *b.Latitude <= 90 &&
		*b.Longitude >= -180 && *b.Longitude <= 180
}

