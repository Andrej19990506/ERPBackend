package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// RecipeExam представляет экзамен по рецепту для сотрудников
// ВАЖНО: StaffID - это внешний ID, связь с staff-service через gRPC (read-only)
type RecipeExam struct {
	ID          string    `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID    string    `json:"recipe_id" gorm:"type:uuid;not null;index"`
	StaffID     string    `json:"staff_id" gorm:"type:uuid;not null;index"` // Внешний ID (staff-service)
	Status      string    `json:"status" gorm:"type:varchar(50);not null;default:'pending'"` // "pending", "passed", "failed"
	Score       int       `json:"score" gorm:"default:0"` // Баллы (0-100)
	PassedAt    *time.Time `json:"passed_at" gorm:"type:timestamp"` // Дата сдачи
	ExaminedBy  string    `json:"examined_by" gorm:"type:varchar(255)"` // Кто проверил
	Notes       string    `json:"notes" gorm:"type:text"` // Заметки технолога
	CreatedAt   time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time `json:"updated_at" gorm:"autoUpdateTime"`
	
	// Relations
	Recipe      *Recipe   `json:"recipe,omitempty" gorm:"foreignKey:RecipeID"`
	// Staff - через gRPC клиент (не храним в БД)
}

// TableName указывает имя таблицы
func (RecipeExam) TableName() string {
	return "recipe_exams"
}

// BeforeCreate генерирует UUID
func (re *RecipeExam) BeforeCreate(tx *gorm.DB) error {
	if re.ID == "" {
		re.ID = uuid.New().String()
	}
	return nil
}

