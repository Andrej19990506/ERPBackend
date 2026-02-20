package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ============================================================================
// ProductUoMConversion – Конверсия закупочных единиц в базовые для продуктов
// ============================================================================
// Пример: Продукт "Оливковое масло" имеет purchase_unit = "Ящик 12×1л",
//         base_unit = "мл", multiplier = 12000.
//         Таким образом, 1 Ящик = 12 000 мл.

type ProductUoMConversion struct {
	ID              string          `json:"id" gorm:"type:uuid;primaryKey"`
	NomenclatureID  string          `json:"nomenclature_id" gorm:"type:uuid;not null;index"`
	Nomenclature    *NomenclatureItem `gorm:"foreignKey:NomenclatureID" json:"nomenclature,omitempty"`
	PurchaseUnit    string          `json:"purchase_unit" gorm:"type:varchar(100);not null"`   // "Ящик 12×1л", "Мешок 25кг"
	BaseUnit        string          `json:"base_unit" gorm:"type:varchar(20);not null"`        // должен совпадать с nomenclature_items.base_unit
	Multiplier      decimal.Decimal `json:"multiplier" gorm:"type:numeric(14,4);not null"`     // 1 закупочная_единица = multiplier × базовая_единица
	IsDefault       bool            `json:"is_default" gorm:"default:true"`                     // является ли конверсия по умолчанию
	CreatedAt       time.Time       `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time       `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt       gorm.DeletedAt  `json:"deleted_at,omitempty" gorm:"index"`
}

func (ProductUoMConversion) TableName() string { return "product_uom_conversions" }

func (p *ProductUoMConversion) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	return nil
}

// ============================================================================
// ProductInventory – Текущие остатки на складе с Взвешенной Средней Стоимостью (WAC)
// ============================================================================
// Одна строка на комбинацию (номенклатура, филиал).
// quantity_on_hand ВСЕГДА в базовых единицах (граммы, миллилитры, штуки).
// Формула WAC:
//   новая_wac = (старое_кол-во * старая_wac + входящее_кол-во * входящая_цена)
//               / (старое_кол-во + входящее_кол-во)

type ProductInventory struct {
	ID               string          `json:"id" gorm:"type:uuid;primaryKey"`
	NomenclatureID   string          `json:"nomenclature_id" gorm:"type:uuid;not null;uniqueIndex:uq_product_inventory"`
	Nomenclature     *NomenclatureItem `gorm:"foreignKey:NomenclatureID" json:"nomenclature,omitempty"`
	BranchID         string          `json:"branch_id" gorm:"type:uuid;not null;uniqueIndex:uq_product_inventory;index"`
	QuantityOnHand   decimal.Decimal `json:"quantity_on_hand" gorm:"type:numeric(16,4);not null;default:0"`     // количество на руках (в базовых единицах)
	TotalCostValue   decimal.Decimal `json:"total_cost_value" gorm:"type:numeric(16,4);not null;default:0"`     // общая стоимость остатков = сумма(кол-во × себестоимость)
	WeightedAvgCost  decimal.Decimal `json:"weighted_avg_cost" gorm:"type:numeric(16,6);not null;default:0"`    // взвешенная средняя стоимость за 1 базовую единицу
	LastReceiptDate  *time.Time      `json:"last_receipt_date"`                                                  // дата последнего прихода товара
	LastDepletionDate *time.Time     `json:"last_depletion_date"`                                                // дата последнего списания
	CreatedAt        time.Time       `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt        time.Time       `json:"updated_at" gorm:"autoUpdateTime"`
}

func (ProductInventory) TableName() string { return "product_inventory" }

func (p *ProductInventory) BeforeCreate(tx *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	return nil
}

// ============================================================================
// InventoryLog – Неизменяемый журнал складских транзакций (только добавление)
// ============================================================================

type InventoryLog struct {
	ID               string          `json:"id" gorm:"type:uuid;primaryKey"`
	NomenclatureID   string          `json:"nomenclature_id" gorm:"type:uuid;not null;index:idx_invlog_nom_branch_date"`
	Nomenclature     *NomenclatureItem `gorm:"foreignKey:NomenclatureID" json:"nomenclature,omitempty"`
	BranchID         string          `json:"branch_id" gorm:"type:uuid;not null;index:idx_invlog_nom_branch_date"`
	TransactionType  string          `json:"transaction_type" gorm:"type:varchar(30);not null;index"` // приход_товара, списание_KDS, корректировка, отходы, производство, перемещение
	ReferenceType    string          `json:"reference_type" gorm:"type:varchar(50)"`                  // накладная, заказ, рецепт, вручную
	ReferenceID      *string         `json:"reference_id" gorm:"type:uuid;index"`

	OpeningBalance   decimal.Decimal `json:"opening_balance" gorm:"type:numeric(16,4);not null"`         // остаток на начало операции
	IncomingQty      decimal.Decimal `json:"incoming_qty" gorm:"type:numeric(16,4);not null;default:0"`  // входящее количество
	OutgoingQty      decimal.Decimal `json:"outgoing_qty" gorm:"type:numeric(16,4);not null;default:0"`  // исходящее количество (положительное число)
	ClosingBalance   decimal.Decimal `json:"closing_balance" gorm:"type:numeric(16,4);not null"`         // остаток на конец операции

	UnitCost         *decimal.Decimal `json:"unit_cost" gorm:"type:numeric(16,6)"`   // себестоимость за 1 базовую единицу на момент операции
	TotalCost        *decimal.Decimal `json:"total_cost" gorm:"type:numeric(16,4)"`  // входящее × unit_cost ИЛИ исходящее × WAC
	WACAfter         *decimal.Decimal `json:"wac_after" gorm:"type:numeric(16,6)"`   // WAC после данной операции

	PurchaseQty      *decimal.Decimal `json:"purchase_qty" gorm:"type:numeric(14,4)"` // исходное кол-во в закупочных единицах
	PurchaseUnit     string           `json:"purchase_unit" gorm:"type:varchar(100)"` // единица закупки
	ConversionUsed   *decimal.Decimal `json:"conversion_used" gorm:"type:numeric(14,4)"` // использованный коэффициент конверсии

	PerformedBy      string          `json:"performed_by" gorm:"type:varchar(255);not null;default:'system'"` // кто выполнил операцию
	Notes            string          `json:"notes" gorm:"type:text"`                                           // примечания
	CreatedAt        time.Time       `json:"created_at" gorm:"autoCreateTime;index:idx_invlog_nom_branch_date"`
}

func (InventoryLog) TableName() string { return "inventory_log" }

func (l *InventoryLog) BeforeCreate(tx *gorm.DB) error {
	if l.ID == "" {
		l.ID = uuid.New().String()
	}
	return nil
}

// ============================================================================
// DTO для запросов и ответов
// ============================================================================

// GoodsReceiptLineItem представляет одну строку в запросе на приход товара
type GoodsReceiptLineItem struct {
	NomenclatureID string          `json:"nomenclature_id" binding:"required"`
	PurchaseQty    decimal.Decimal `json:"purchase_qty" binding:"required"`     // кол-во в закупочных единицах (например, 2 Ящика)
	PurchaseUnit   string          `json:"purchase_unit"`                       // "Ящик 12×1л" – если пустое, используется конверсия по умолчанию
	UnitPrice      decimal.Decimal `json:"unit_price" binding:"required"`       // цена за 1 закупочную единицу
	ExpiryDate     string          `json:"expiry_date"`                         // срок годности (необязательно), формат "2006-01-02"
}

// GoodsReceiptRequest это запрос для POST /api/v1/inventory/goods-receipt (приход товара)
type GoodsReceiptRequest struct {
	InvoiceID      string                 `json:"invoice_id"`
	InvoiceNumber  string                 `json:"invoice_number"`                  // номер накладной
	BranchID       string                 `json:"branch_id" binding:"required"`    // филиал
	CounterpartyID string                 `json:"counterparty_id"`                 // контрагент (поставщик)
	InvoiceDate    string                 `json:"invoice_date"`                    // дата накладной "2006-01-02"
	IsPaidCash     bool                   `json:"is_paid_cash"`                    // оплачено наличными
	PerformedBy    string                 `json:"performed_by" binding:"required"` // кто выполнил операцию
	Lines          []GoodsReceiptLineItem `json:"lines" binding:"required,min=1"`  // строки накладной (минимум 1)
	Notes          string                 `json:"notes"`                           // примечания
}

// GoodsReceiptResponse это результат операции прихода товара
type GoodsReceiptResponse struct {
	InvoiceID    string                   `json:"invoice_id"`     // ID накладной
	LinesCreated int                      `json:"lines_created"`  // количество созданных строк
	TotalAmount  decimal.Decimal          `json:"total_amount"`   // общая сумма
	Details      []GoodsReceiptLineResult `json:"details"`        // детали по каждой строке
}

// GoodsReceiptLineResult это детализация результата по одной строке
type GoodsReceiptLineResult struct {
	NomenclatureID   string          `json:"nomenclature_id"`
	NomenclatureName string          `json:"nomenclature_name"`           // название номенклатуры
	PurchaseQty      decimal.Decimal `json:"purchase_qty"`                // кол-во в закупочных единицах
	PurchaseUnit     string          `json:"purchase_unit"`               // закупочная единица
	BaseQty          decimal.Decimal `json:"base_qty"`                    // кол-во в базовых единицах
	BaseUnit         string          `json:"base_unit"`                   // базовая единица
	UnitCostBase     decimal.Decimal `json:"unit_cost_base"`              // себестоимость за 1 базовую единицу
	LineTotalCost    decimal.Decimal `json:"line_total_cost"`             // общая стоимость строки
	NewWAC           decimal.Decimal `json:"new_wac"`                     // обновлённая WAC за базовую единицу
	NewQtyOnHand     decimal.Decimal `json:"new_qty_on_hand"`             // новое количество на руках
}

// KDSDepletionRequest запускает списание товара со склада при завершении заказа на KDS (Kitchen Display System)
type KDSDepletionRequest struct {
	RecipeID    string          `json:"recipe_id" binding:"required"`    // ID рецепта
	Quantity    decimal.Decimal `json:"quantity" binding:"required"`     // количество порций
	BranchID    string          `json:"branch_id" binding:"required"`    // филиал
	OrderID     string          `json:"order_id"`                        // ID заказа
	PerformedBy string          `json:"performed_by"`                    // кто выполнил операцию
}

