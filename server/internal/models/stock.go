package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// StockBatch представляет партию товара с отслеживанием срока годности
type StockBatch struct {
	ID                string            `json:"id" gorm:"type:uuid;primaryKey"`
	NomenclatureID    string            `json:"nomenclature_id" gorm:"type:uuid;not null;index"`
	Nomenclature      *NomenclatureItem `gorm:"foreignKey:NomenclatureID" json:"nomenclature,omitempty"`
	BranchID          string            `json:"branch_id" gorm:"type:uuid;not null;index"`
	Quantity          float64           `json:"quantity" gorm:"type:decimal(10,2);not null"`
	Unit              string            `json:"unit" gorm:"type:varchar(20);not null"`
	CostPerUnit       float64           `json:"cost_per_unit" gorm:"type:decimal(10,2);default:0"`
	CreatedAt         time.Time         `json:"created_at" gorm:"autoCreateTime;index"`
	ExpiryAt          *time.Time        `json:"expiry_at" gorm:"index"`               // NULL если срок годности не отслеживается
	Source            string            `json:"source" gorm:"type:varchar(50)"`       // 'invoice', 'production', 'adjustment'
	SourceReferenceID *string           `json:"source_reference_id" gorm:"type:uuid"` // ID накладной, производства и т.д. (deprecated, используйте InvoiceID)
	InvoiceID         *string           `json:"invoice_id" gorm:"type:uuid;index"`    // FK на invoices (для накладных)
	Invoice           *Invoice          `gorm:"foreignKey:InvoiceID" json:"invoice,omitempty"`
	RemainingQuantity float64           `json:"remaining_quantity" gorm:"type:decimal(10,2);not null"` // Остаток после списаний
	IsExpired         bool              `json:"is_expired" gorm:"default:false;index"`
	UpdatedAt         time.Time         `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt         gorm.DeletedAt    `json:"deleted_at,omitempty" gorm:"index"`

	// Virtual fields for UI
	DaysUntilExpiry  int     `json:"days_until_expiry" gorm:"-"`
	HoursUntilExpiry float64 `json:"hours_until_expiry" gorm:"-"`
	IsAtRisk         bool    `json:"is_at_risk" gorm:"-"`     // Риск испортиться до продажи
	SalesVelocity    float64 `json:"sales_velocity" gorm:"-"` // Скорость продаж (ед/день)
}

// TableName указывает имя таблицы
func (StockBatch) TableName() string {
	return "stock_batches"
}

// BeforeCreate генерирует UUID
func (s *StockBatch) BeforeCreate(tx *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.New().String()
	}
	if s.RemainingQuantity == 0 {
		s.RemainingQuantity = s.Quantity
	}
	return nil
}

// Recipe представляет рецепт/технологическую карту блюда
type Recipe struct {
	ID             string  `json:"id" gorm:"type:uuid;primaryKey"`
	Name           string  `json:"name" gorm:"type:varchar(255);not null"`
	Description    string  `json:"description" gorm:"type:text"`
	MenuItemID     *string `json:"menu_item_id" gorm:"type:uuid;index"`              // Связь с позицией меню
	StationIDs     string  `json:"station_ids" gorm:"type:text"`                     // JSON массив ID станций, через которые проходит блюдо (обязательно, например: ["station-uuid-1", "station-uuid-2"])
	PortionSize    float64 `json:"portion_size" gorm:"type:decimal(10,2);default:1"` // Количество порций
	Unit           string  `json:"unit" gorm:"type:varchar(20);default:'pcs'"`       // Единица измерения порции
	IsSemiFinished bool    `json:"is_semi_finished" gorm:"default:false"`            // Флаг полуфабриката
	IsActive       bool    `json:"is_active" gorm:"default:true"`
	// Конструктор «Своя пицца»: одна запись-шаблон без полного состава ингредиентов
	IsCustomBuilder bool   `json:"is_custom_builder" gorm:"default:false"`
	BasePrice       int    `json:"base_price" gorm:"default:0"`     // Базовая цена основы (тесто+соус) в рублях
	BuilderConfig   string `json:"builder_config" gorm:"type:text"` // JSON: size_options, dough_options, min_toppings, max_toppings
	// Recipe Book fields (Frontend Knowledge Base)
	InstructionText string         `json:"instruction_text" gorm:"type:text"` // Пошаговая инструкция в Markdown
	VideoURL        string         `json:"video_url" gorm:"type:text"`        // Ссылка на видео в S3
	PhotoURLs       string         `json:"photo_urls" gorm:"type:jsonb"`      // JSONB массив ссылок на фото в S3 (оптимизировано для индексации)
	CreatedAt       time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt       gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`

	// Relations
	Ingredients []RecipeIngredient `json:"ingredients" gorm:"foreignKey:RecipeID"`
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

// RecipeIngredient представляет ингредиент в рецепте (BOM - Bill of Materials)
type RecipeIngredient struct {
	ID                 string            `json:"id" gorm:"type:uuid;primaryKey"`
	RecipeID           string            `json:"recipe_id" gorm:"type:uuid;not null;index"`
	VariantID          *string           `json:"variant_id" gorm:"type:uuid;index"`      // NULL = базовые ингредиенты рецепта, UUID = ингредиенты варианта
	NomenclatureID     *string           `json:"nomenclature_id" gorm:"type:uuid;index"` // NULL если это вложенный рецепт
	Nomenclature       *NomenclatureItem `gorm:"foreignKey:NomenclatureID" json:"nomenclature,omitempty"`
	IngredientRecipeID *string           `json:"ingredient_recipe_id" gorm:"type:uuid;index"`                      // NULL если это сырье, UUID рецепта если это полуфабрикат
	IngredientRecipe   *Recipe           `gorm:"foreignKey:IngredientRecipeID" json:"ingredient_recipe,omitempty"` // Связь с рецептом-полуфабрикатом

	// Количества (ВСЕГДА в базовых единицах: g, ml, pcs)
	GrossQuantity float64 `json:"gross_quantity" gorm:"type:decimal(15,6)"`          // Количество брутто (до обработки/потерь)
	NetQuantity   float64 `json:"net_quantity" gorm:"type:decimal(15,6);not null"`   // Количество нетто (после обработки/потерь)
	Quantity      float64 `json:"quantity" gorm:"-"`                                 // Алиас для API: при сохранении копируется в Gross/Net, при отдаче — из gross_quantity
	Unit          string  `json:"unit" gorm:"type:varchar(20);not null;default:'g'"` // Единица измерения (базовая: g, ml, pcs)

	// Учет потерь
	WastePercentage float64 `json:"waste_percentage" gorm:"type:decimal(5,2);default:0.00"` // Процент потерь: (брутто - нетто) / брутто * 100

	// Иерархия и сортировка
	NestingLevel int `json:"nesting_level" gorm:"type:integer;default:0;index"` // 0=прямой ингредиент, 1=ингредиент полуфабриката
	SortOrder    int `json:"sort_order" gorm:"type:integer;default:0;index"`    // Порядок сортировки

	// Метаданные
	ProcessingNotes string    `json:"processing_notes" gorm:"type:text"` // Примечания по обработке (очистка, нарезка и т.п.)
	IsOptional      bool      `json:"is_optional" gorm:"default:false"`  // Опциональный ингредиент
	CreatedAt       time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

// TableName указывает имя таблицы
func (RecipeIngredient) TableName() string {
	return "recipe_ingredients"
}

// BeforeCreate генерирует UUID и синхронизирует quantity -> gross_quantity/net_quantity для совместимости с API
func (ri *RecipeIngredient) BeforeCreate(tx *gorm.DB) error {
	if ri.ID == "" {
		ri.ID = uuid.New().String()
	}
	// Если клиент прислал "quantity", а gross_quantity/net_quantity не заданы — копируем
	if ri.Quantity > 0 && ri.GrossQuantity == 0 && ri.NetQuantity == 0 {
		ri.GrossQuantity = ri.Quantity
		ri.NetQuantity = ri.Quantity
	}
	return nil
}

// AfterFind заполняет quantity для ответа API (фронт ожидает quantity)
func (ri *RecipeIngredient) AfterFind(tx *gorm.DB) error {
	if ri.GrossQuantity > 0 {
		ri.Quantity = ri.GrossQuantity
	} else if ri.NetQuantity > 0 {
		ri.Quantity = ri.NetQuantity
	}
	return nil
}

// RecipeNode представляет узел в иерархической структуре папок для рецептов
type RecipeNode struct {
	ID        string         `json:"id" gorm:"type:uuid;primaryKey"`
	Name      string         `json:"name" gorm:"type:varchar(255);not null"`
	ParentID  *string        `json:"parent_id" gorm:"type:uuid;index"`            // NULL для корневого уровня
	IsFolder  bool           `json:"is_folder" gorm:"default:false;index"`        // true для папки, false для рецепта
	RecipeID  *string        `json:"recipe_id" gorm:"type:uuid;index"`            // NULL для папок, UUID рецепта для узлов-рецептов
	Recipe    *Recipe        `gorm:"foreignKey:RecipeID" json:"recipe,omitempty"` // Связь с рецептом
	GridCol   *int           `json:"grid_col" gorm:"type:integer;default:0"`      // Позиция в сетке (колонка)
	GridRow   *int           `json:"grid_row" gorm:"type:integer;default:0"`      // Позиция в сетке (строка)
	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`

	// Virtual fields
	Parent        *RecipeNode  `gorm:"foreignKey:ParentID" json:"parent,omitempty"`
	Children      []RecipeNode `gorm:"foreignKey:ParentID" json:"children,omitempty"`
	ChildrenCount int          `json:"children_count" gorm:"-"` // Количество дочерних элементов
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

// StockMovement представляет движение остатков (списание, оприходование)
type StockMovement struct {
	ID                string           `json:"id" gorm:"type:uuid;primaryKey"`
	StockBatchID      *string          `json:"stock_batch_id" gorm:"type:uuid;index"` // NULL для движений без привязки к партии
	Batch             *StockBatch      `gorm:"foreignKey:StockBatchID" json:"batch,omitempty"`
	NomenclatureID    string           `json:"nomenclature_id" gorm:"type:uuid;not null;index"`
	Nomenclature      NomenclatureItem `gorm:"foreignKey:NomenclatureID" json:"nomenclature,omitempty"`
	BranchID          string           `json:"branch_id" gorm:"type:uuid;not null;index"`
	Quantity          float64          `json:"quantity" gorm:"type:decimal(10,2);not null"` // Положительное = приход, отрицательное = расход
	Unit              string           `json:"unit" gorm:"type:varchar(20);not null"`
	MovementType      string           `json:"movement_type" gorm:"type:varchar(50);not null;index"` // 'sale', 'production', 'waste', 'adjustment', 'invoice'
	SourceReferenceID *string          `json:"source_reference_id" gorm:"type:uuid"`                 // ID продажи, производства, накладной (deprecated, используйте InvoiceID)
	InvoiceID         *string          `json:"invoice_id" gorm:"type:uuid;index"`                    // FK на invoices (для накладных)
	Invoice           *Invoice         `gorm:"foreignKey:InvoiceID" json:"invoice,omitempty"`
	PerformedBy       string           `json:"performed_by" gorm:"type:varchar(255)"` // Username или ID пользователя
	Notes             string           `json:"notes" gorm:"type:text"`
	CreatedAt         time.Time        `json:"created_at" gorm:"autoCreateTime;index"`
	DeletedAt         gorm.DeletedAt   `json:"deleted_at,omitempty" gorm:"index"`
}

// TableName указывает имя таблицы
func (StockMovement) TableName() string {
	return "stock_movements"
}

// BeforeCreate генерирует UUID
func (sm *StockMovement) BeforeCreate(tx *gorm.DB) error {
	if sm.ID == "" {
		sm.ID = uuid.New().String()
	}
	return nil
}

// ExpiryAlert представляет уведомление о сроке годности
type ExpiryAlert struct {
	ID           string     `json:"id" gorm:"type:uuid;primaryKey"`
	StockBatchID string     `json:"stock_batch_id" gorm:"type:uuid;not null;index"`
	Batch        StockBatch `gorm:"foreignKey:StockBatchID" json:"batch,omitempty"`
	AlertType    string     `json:"alert_type" gorm:"type:varchar(20);not null;index"` // 'warning' (3 часа до), 'critical' (просрочено)
	ExpiresAt    time.Time  `json:"expires_at" gorm:"index"`
	IsRead       bool       `json:"is_read" gorm:"default:false;index"`
	IsResolved   bool       `json:"is_resolved" gorm:"default:false;index"` // Решено (товар списан или продан)
	CreatedAt    time.Time  `json:"created_at" gorm:"autoCreateTime;index"`
	ResolvedAt   *time.Time `json:"resolved_at"`
}

// TableName указывает имя таблицы
func (ExpiryAlert) TableName() string {
	return "expiry_alerts"
}

// BeforeCreate генерирует UUID
func (ea *ExpiryAlert) BeforeCreate(tx *gorm.DB) error {
	if ea.ID == "" {
		ea.ID = uuid.New().String()
	}
	return nil
}

// ProductionAct представляет акт производства готовых изделий/полуфабрикатов
type ProductionAct struct {
	ID             string            `json:"id" gorm:"type:uuid;primaryKey"`
	BranchID       string            `json:"branch_id" gorm:"type:uuid;not null;index"`
	Branch         *Branch           `gorm:"foreignKey:BranchID" json:"branch,omitempty"`
	OutputItemID   string            `json:"output_item_id" gorm:"type:uuid;not null;index"`
	OutputItem     *NomenclatureItem `gorm:"foreignKey:OutputItemID" json:"output_item,omitempty"`
	OutputRecipeID *string           `json:"output_recipe_id" gorm:"type:uuid;index"`
	OutputRecipe   *Recipe           `gorm:"foreignKey:OutputRecipeID" json:"output_recipe,omitempty"`
	OutputQuantity float64           `json:"output_quantity" gorm:"type:decimal(15,6);not null"`
	OutputUnit     string            `json:"output_unit" gorm:"type:varchar(20);not null"`

	// Статус акта
	Status string `json:"status" gorm:"type:varchar(20);default:'DRAFT'"` // DRAFT, CONFIRMED, CANCELLED

	// Снимок рецепта (заморожен на момент производства)
	IngredientSnapshot string `json:"ingredient_snapshot" gorm:"type:jsonb"` // JSON массив ингредиентов

	// Калькуляция себестоимости
	TotalCost   float64 `json:"total_cost" gorm:"type:decimal(12,2);default:0"`
	CostPerUnit float64 `json:"cost_per_unit" gorm:"type:decimal(12,4);default:0"`

	// Метаданные
	ProductionDate time.Time      `json:"production_date" gorm:"default:CURRENT_TIMESTAMP;index"`
	PerformedBy    string         `json:"performed_by" gorm:"type:varchar(255)"`
	Notes          string         `json:"notes" gorm:"type:text"`
	CreatedAt      time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `json:"deleted_at,omitempty" gorm:"index"`
}

// TableName указывает имя таблицы
func (ProductionAct) TableName() string {
	return "production_acts"
}

// BeforeCreate генерирует UUID
func (pa *ProductionAct) BeforeCreate(tx *gorm.DB) error {
	if pa.ID == "" {
		pa.ID = uuid.New().String()
	}
	return nil
}

// GetIngredientSnapshot десериализует снимок ингредиентов
func (pa *ProductionAct) GetIngredientSnapshot() ([]map[string]interface{}, error) {
	if pa.IngredientSnapshot == "" {
		return []map[string]interface{}{}, nil
	}
	var snapshot []map[string]interface{}
	if err := json.Unmarshal([]byte(pa.IngredientSnapshot), &snapshot); err != nil {
		return nil, err
	}
	return snapshot, nil
}

// SetIngredientSnapshot сериализует снимок ингредиентов
func (pa *ProductionAct) SetIngredientSnapshot(snapshot []map[string]interface{}) error {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	pa.IngredientSnapshot = string(data)
	return nil
}
