package models

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// KitchenNotificationType типы уведомлений для кухни
const (
	KitchenNotificationLowStock               = "low_stock"
	KitchenNotificationExpiryRisk             = "expiry_risk"
	KitchenNotificationInsufficientIngredient = "insufficient_ingredient"
	KitchenNotificationOther                  = "other"
)

// NotificationCategoryCode категория источника уведомления (для гибрида: общая вкладка + вкладка в каждом разделе).
const (
	NotificationCategoryWarehouse            = "warehouse"
	NotificationCategoryTechnologist         = "technologist"
	NotificationCategoryHR                   = "hr"
	NotificationCategoryProductionManagement = "production_management"
)

// JSONB type for payload
type JSONB map[string]interface{}

func (j JSONB) Value() (driver.Value, error) {
	if j == nil {
		return nil, nil
	}
	return json.Marshal(j)
}

func (j *JSONB) Scan(value interface{}) error {
	if value == nil {
		*j = nil
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("invalid type for JSONB")
	}
	return json.Unmarshal(b, j)
}

// KitchenNotification уведомление для KDS (низкий остаток, срок годности, нехватка по заказу).
// CategoryCode: warehouse, technologist, hr, production_management — для гибрида (общая вкладка + вкладка в разделе).
type KitchenNotification struct {
	ID           string         `json:"id" gorm:"type:uuid;primaryKey"`
	BranchID     string         `json:"branch_id" gorm:"type:uuid;not null;index"`
	StationID    *string        `json:"station_id,omitempty" gorm:"type:uuid;index"`
	CategoryCode string         `json:"category_code" gorm:"type:varchar(50);not null;default:technologist;index"`
	Type         string         `json:"type" gorm:"type:varchar(50);not null"`
	Title        string         `json:"title" gorm:"type:varchar(255);not null"`
	Message      string         `json:"message" gorm:"type:text;not null"`
	Payload      JSONB          `json:"payload" gorm:"type:jsonb;default:'{}'"`
	IsRead       bool           `json:"is_read" gorm:"not null;default:false"`
	CreatedAt    time.Time      `json:"created_at" gorm:"not null;autoCreateTime;index"`
	DeletedAt    gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
}

func (KitchenNotification) TableName() string {
	return "kitchen_notifications"
}

func (k *KitchenNotification) BeforeCreate(tx *gorm.DB) error {
	if k.ID == "" {
		k.ID = uuid.New().String()
	}
	if k.Payload == nil {
		k.Payload = JSONB{}
	}
	return nil
}
