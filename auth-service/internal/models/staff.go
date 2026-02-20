package models

import (
	"time"

	"gorm.io/gorm"
)

// StaffStatus представляет статус сотрудника
type StaffStatus string

const (
	StatusActive      StaffStatus = "Active"
	StatusReserve     StaffStatus = "Reserve"
	StatusBlacklisted StaffStatus = "Blacklisted"
)

// Staff представляет профиль сотрудника
type Staff struct {
	ID        string         `json:"id" gorm:"type:uuid;primaryKey"`
	UserID    string         `json:"user_id" gorm:"type:uuid;not null;uniqueIndex"`
	RoleName  string         `json:"role_name" gorm:"type:varchar(100);not null;default:'employee';index"`
	Status    StaffStatus    `json:"status" gorm:"type:varchar(20);default:'Active'"`
	BranchID  string         `json:"branch_id" gorm:"type:varchar(255);not null;index"`
	KdsPin    *string        `json:"kds_pin,omitempty" gorm:"type:varchar(20);index"`
	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`

	// Связи
	User *User `json:"user,omitempty" gorm:"foreignKey:UserID;references:ID"`
}

// TableName возвращает имя таблицы
func (Staff) TableName() string {
	return "staff"
}

// IsActive проверяет, активен ли сотрудник
func (s *Staff) IsActive() bool {
	return s.Status == StatusActive
}
