package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Recipe представляет рецепт блюда
type Recipe struct {
	ID             string         `json:"id" gorm:"type:uuid;primaryKey"`
	Name           string         `json:"name" gorm:"type:varchar(255);not null"`
	Description    string         `json:"description" gorm:"type:text"`
	MenuItemID     *string        `json:"menu_item_id" gorm:"type:uuid;index"` // Связь с позицией меню (read-only, через gRPC)
	StationIDs     string         `json:"station_ids" gorm:"type:text"` // JSON массив ID станций
	PortionSize    float64        `json:"portion_size" gorm:"type:decimal(10,2);default:1"`
	Unit           string         `json:"unit" gorm:"type:varchar(20);default:'pcs'"`
	IsSemiFinished bool           `json:"is_semi_finished" gorm:"default:false"`
	IsActive       bool           `json:"is_active" gorm:"default:true"`
	
	// Конструктор «Своя пицца»
	IsCustomBuilder bool   `json:"is_custom_builder" gorm:"default:false"`
	BasePrice       int    `json:"base_price" gorm:"default:0"`
	BuilderConfig   string `json:"builder_config" gorm:"type:text"` // JSON: size_options, dough_options, min_toppings, max_toppings
	
	// Recipe Book fields
	InstructionText string        `json:"instruction_text" gorm:"type:text"`
	VideoURL        string        `json:"video_url" gorm:"type:text"`
	PhotoURLs       string        `json:"photo_urls" gorm:"type:jsonb"`
	
	// Версионирование
	CurrentVersion  int           `json:"current_version" gorm:"default:1"`
	
	CreatedAt      time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`

	// Relations
	Ingredients []RecipeIngredient `json:"ingredients" gorm:"foreignKey:RecipeID"`
	Versions    []RecipeVersion    `json:"versions,omitempty" gorm:"foreignKey:RecipeID"`
	Nodes       []RecipeNode       `json:"nodes,omitempty" gorm:"foreignKey:RecipeID"`
}

// TableName указывает имя таблицы
func (Recipe) TableName() string {
	return "recipes"
}

// BeforeCreate генерирует UUID
func (r *Recipe) BeforeCreate(tx *gorm.DB) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}
	return nil
}

// GetStationIDs возвращает массив ID станций из JSON строки
func (r *Recipe) GetStationIDs() ([]string, error) {
	if r.StationIDs == "" {
		return []string{}, nil
	}
	var stationIDs []string
	if err := json.Unmarshal([]byte(r.StationIDs), &stationIDs); err != nil {
		return nil, err
	}
	return stationIDs, nil
}

// SetStationIDs устанавливает массив ID станций в JSON строку
func (r *Recipe) SetStationIDs(stationIDs []string) error {
	if len(stationIDs) == 0 {
		r.StationIDs = "[]"
		return nil
	}
	data, err := json.Marshal(stationIDs)
	if err != nil {
		return err
	}
	r.StationIDs = string(data)
	return nil
}

// GetPhotoURLs возвращает массив URL фото из JSONB
func (r *Recipe) GetPhotoURLs() ([]string, error) {
	if r.PhotoURLs == "" {
		return []string{}, nil
	}
	var photoURLs []string
	if err := json.Unmarshal([]byte(r.PhotoURLs), &photoURLs); err != nil {
		return nil, err
	}
	return photoURLs, nil
}

// SetPhotoURLs устанавливает массив URL фото в JSONB
func (r *Recipe) SetPhotoURLs(photoURLs []string) error {
	if len(photoURLs) == 0 {
		r.PhotoURLs = "[]"
		return nil
	}
	data, err := json.Marshal(photoURLs)
	if err != nil {
		return err
	}
	r.PhotoURLs = string(data)
	return nil
}

