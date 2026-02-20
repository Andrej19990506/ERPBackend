package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// UserRole представляет роль пользователя в системе
type UserRole string

const (
	RoleCustomer     UserRole = "customer"
	RoleCourier      UserRole = "courier"
	RoleKitchenStaff UserRole = "kitchen_staff"
	RoleTechnologist UserRole = "technologist"
	RoleAdmin        UserRole = "admin"
)

// UserStatus представляет статус аккаунта пользователя
type UserStatus string

const (
	UserStatusActive    UserStatus = "active"
	UserStatusInactive  UserStatus = "inactive"
	UserStatusSuspended UserStatus = "suspended"
)

// User представляет пользователя системы
type User struct {
	ID           string     `json:"id" gorm:"type:uuid;primaryKey"`
	Name         *string    `json:"name" gorm:"type:varchar(255)"`
	Email        *string    `json:"email" gorm:"type:varchar(255);uniqueIndex:idx_users_email,where:email IS NOT NULL"`
	Phone        string     `json:"phone" gorm:"type:varchar(20);uniqueIndex;not null"`
	PasswordHash *string    `json:"-" gorm:"type:varchar(255)"`
	Role         UserRole   `json:"role" gorm:"type:varchar(50);not null;default:'customer';index:idx_users_role_status"`
	Status       UserStatus `json:"status" gorm:"type:varchar(20);not null;default:'active';index:idx_users_role_status"`
	CreatedAt    time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time  `json:"updated_at" gorm:"autoUpdateTime"`

	// Связи
	Staff *Staff `json:"staff,omitempty" gorm:"foreignKey:UserID;references:ID"`
}

// TableName указывает имя таблицы
func (User) TableName() string {
	return "users"
}

// BeforeCreate генерирует UUID если не указан
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.ID == "" {
		u.ID = uuid.New().String()
	}
	return nil
}

// IsActive проверяет, активен ли пользователь
func (u *User) IsActive() bool {
	return u.Status == UserStatusActive
}

// AutoMigrate выполняет миграции для User
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&User{},
		&Staff{},
		&SuperAdmin{},
	)
}
