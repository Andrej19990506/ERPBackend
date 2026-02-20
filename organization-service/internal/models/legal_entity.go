package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LegalEntity представляет юридическое лицо (ИП, ООО и т.д.)
type LegalEntity struct {
	ID        string         `json:"id" gorm:"type:uuid;primaryKey"`
	Name      string         `json:"name" gorm:"type:varchar(255);not null;uniqueIndex"`
	INN       string         `json:"inn" gorm:"type:varchar(12);uniqueIndex"` // ИНН
	Type      string         `json:"type" gorm:"type:varchar(50);default:'IP'"` // IP, OOO, etc
	Timezone  string         `json:"timezone" gorm:"type:varchar(50);default:'Asia/Krasnoyarsk'"` // Часовой пояс по умолчанию (IANA timezone)
	IsActive  bool           `json:"is_active" gorm:"default:true"`
	
	// Финансовые реквизиты (для finance-service)
	BankAccount    string `json:"bank_account" gorm:"type:varchar(255)"`    // Банковский счет
	BIC            string `json:"bic" gorm:"type:varchar(9)"`               // БИК банка
	TaxSystem      string `json:"tax_system" gorm:"type:varchar(50)"`        // Система налогообложения (УСН, ОСН, ЕНВД и т.д.)
	CashRegisterID string `json:"cash_register_id" gorm:"type:varchar(255)"` // ID кассового аппарата (для онлайн-касс)
	
	// Версионирование для кэша
	Version   int64          `json:"version" gorm:"default:1"` // Инкрементируется при каждом обновлении
	
	// Аудит
	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	CreatedBy string         `json:"created_by" gorm:"type:varchar(255)"` // Кто создал (user_id из auth-service)
	UpdatedBy string         `json:"updated_by" gorm:"type:varchar(255)"` // Кто обновил (user_id из auth-service)
	DeletedAt gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
}

// TableName указывает имя таблицы
func (LegalEntity) TableName() string {
	return "legal_entities"
}

// BeforeCreate генерирует UUID и устанавливает версию
func (le *LegalEntity) BeforeCreate(tx *gorm.DB) error {
	if le.ID == "" {
		le.ID = uuid.New().String()
	}
	if le.Version == 0 {
		le.Version = 1
	}
	return nil
}

// BeforeUpdate инкрементирует версию при обновлении
func (le *LegalEntity) BeforeUpdate(tx *gorm.DB) error {
	le.Version++
	return nil
}

