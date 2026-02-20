package services

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/shopspring/decimal"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/utils"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ============================================================================
// InventoryService – Goods Receipt (WAC), KDS Depletion, Redis Cache
// ============================================================================
// This service owns the "product_inventory" ledger and guarantees:
//   • Zero-discrepancy stock levels via NUMERIC types & SELECT … FOR UPDATE
//   • Weighted Average Cost (WAC) on every Goods Receipt
//   • Redis cache for instant stock visibility in KDS
//   • Negative-stock prevention via CHECK constraint + application-level guard
//   • Immutable inventory_log for full auditability

type InventoryService struct {
	db    *gorm.DB
	redis *utils.RedisClient // may be nil in dev
}

// NewInventoryService creates a new InventoryService
func NewInventoryService(db *gorm.DB, redis *utils.RedisClient) *InventoryService {
	return &InventoryService{db: db, redis: redis}
}

// ---------------------------------------------------------------------------
// Redis cache helpers
// ---------------------------------------------------------------------------

const (
	redisStockKeyPrefix = "inv:stock:"     // inv:stock:{branchID}:{nomenclatureID}
	redisStockTTL       = 10 * time.Minute // aggressive TTL; always write-through
)

// stockCacheEntry is the JSON structure persisted in Redis
type stockCacheEntry struct {
	NomenclatureID  string `json:"nomenclature_id"`
	BranchID        string `json:"branch_id"`
	QuantityOnHand  string `json:"quantity_on_hand"`  // decimal string
	WeightedAvgCost string `json:"weighted_avg_cost"` // decimal string
	BaseUnit        string `json:"base_unit"`
	UpdatedAt       string `json:"updated_at"`
}

func stockCacheKey(branchID, nomenclatureID string) string {
	return redisStockKeyPrefix + branchID + ":" + nomenclatureID
}

// setStockCache writes the current stock position to Redis (fire-and-forget).
func (s *InventoryService) setStockCache(inv *models.ProductInventory, baseUnit string) {
	if s.redis == nil {
		return
	}
	entry := stockCacheEntry{
		NomenclatureID:  inv.NomenclatureID,
		BranchID:        inv.BranchID,
		QuantityOnHand:  inv.QuantityOnHand.StringFixed(4),
		WeightedAvgCost: inv.WeightedAvgCost.StringFixed(6),
		BaseUnit:        baseUnit,
		UpdatedAt:       time.Now().UTC().Format(time.RFC3339),
	}
	data, err := json.Marshal(entry)
	if err != nil {
		log.Printf("⚠️ InventoryService: Redis marshal error: %v", err)
		return
	}
	if err := s.redis.Set(stockCacheKey(inv.BranchID, inv.NomenclatureID), string(data), redisStockTTL); err != nil {
		log.Printf("⚠️ InventoryService: Redis SET error: %v", err)
	}
}

// GetStockFromCache returns cached stock or falls back to Postgres.
func (s *InventoryService) GetStockFromCache(branchID, nomenclatureID string) (*stockCacheEntry, error) {
	if s.redis != nil {
		raw, err := s.redis.Get(stockCacheKey(branchID, nomenclatureID))
		if err == nil && raw != "" {
			var entry stockCacheEntry
			if err := json.Unmarshal([]byte(raw), &entry); err == nil {
				return &entry, nil
			}
		}
	}
	// Fallback: read from Postgres
	var inv models.ProductInventory
	if err := s.db.Where("nomenclature_id = ? AND branch_id = ?", nomenclatureID, branchID).
		First(&inv).Error; err != nil {
		return nil, fmt.Errorf("stock not found: %w", err)
	}
	var nom models.NomenclatureItem
	s.db.Select("base_unit").Where("id = ?", nomenclatureID).First(&nom)

	entry := &stockCacheEntry{
		NomenclatureID:  inv.NomenclatureID,
		BranchID:        inv.BranchID,
		QuantityOnHand:  inv.QuantityOnHand.StringFixed(4),
		WeightedAvgCost: inv.WeightedAvgCost.StringFixed(6),
		BaseUnit:        nom.BaseUnit,
		UpdatedAt:       inv.UpdatedAt.Format(time.RFC3339),
	}
	// Warm cache
	s.setStockCache(&inv, nom.BaseUnit)
	return entry, nil
}

// ---------------------------------------------------------------------------
// UOM Conversion helpers
// ---------------------------------------------------------------------------

// resolveConversion finds the multiplier for a product.
// Priority:
//  1. Explicit product_uom_conversions row matching purchase_unit
//  2. Default product_uom_conversions row for the product
//  3. Standard metric fallback (kg→g = 1000, l→ml = 1000)
func (s *InventoryService) resolveConversion(tx *gorm.DB, nomenclatureID, purchaseUnit string) (decimal.Decimal, string, error) {
	// 1) Try exact match
	if purchaseUnit != "" {
		var conv models.ProductUoMConversion
		err := tx.Where("nomenclature_id = ? AND purchase_unit = ? AND deleted_at IS NULL",
			nomenclatureID, purchaseUnit).First(&conv).Error
		if err == nil {
			return conv.Multiplier, conv.BaseUnit, nil
		}
	}

	// 2) Try default conversion for product
	{
		var conv models.ProductUoMConversion
		err := tx.Where("nomenclature_id = ? AND is_default = true AND deleted_at IS NULL",
			nomenclatureID).First(&conv).Error
		if err == nil {
			return conv.Multiplier, conv.BaseUnit, nil
		}
	}

	// 3) Fallback: use nomenclature_items.inbound_unit → base_unit
	var nom models.NomenclatureItem
	if err := tx.First(&nom, "id = ?", nomenclatureID).Error; err != nil {
		return decimal.Zero, "", fmt.Errorf("nomenclature %s not found: %w", nomenclatureID, err)
	}

	baseUnit := nom.BaseUnit
	inboundUnit := nom.InboundUnit
	if inboundUnit == "" {
		inboundUnit = baseUnit
	}

	// Standard metric conversions
	switch {
	case (inboundUnit == "kg" && baseUnit == "g") || (inboundUnit == "l" && baseUnit == "ml"):
		return decimal.NewFromInt(1000), baseUnit, nil
	case (inboundUnit == "g" && baseUnit == "kg") || (inboundUnit == "ml" && baseUnit == "l"):
		return decimal.NewFromFloat(0.001), baseUnit, nil
	case inboundUnit == baseUnit:
		return decimal.NewFromInt(1), baseUnit, nil
	}

	// Use nomenclature's own conversion_factor if set
	if nom.ConversionFactor > 0 {
		return decimal.NewFromFloat(nom.ConversionFactor), baseUnit, nil
	}

	return decimal.NewFromInt(1), baseUnit, nil
}

// ---------------------------------------------------------------------------
// Goods Receipt (Invoice Entry)
// ---------------------------------------------------------------------------
// ProcessGoodsReceipt handles the arrival of a new shipment.
// For each line item it:
//   1. Resolves the UOM conversion (Purchase Unit → Base Unit)
//   2. Converts purchase_qty to base_qty
//   3. Computes unit_cost in base_unit terms
//   4. Applies WAC formula on product_inventory (SELECT … FOR UPDATE)
//   5. Writes an inventory_log row
//   6. Creates a StockBatch for batch/expiry tracking
//   7. Updates Redis cache
//
// The entire operation runs inside a single Postgres transaction.

func (s *InventoryService) ProcessGoodsReceipt(req models.GoodsReceiptRequest) (*models.GoodsReceiptResponse, error) {
	if len(req.Lines) == 0 {
		return nil, fmt.Errorf("no line items in goods receipt")
	}

	resp := &models.GoodsReceiptResponse{
		Details: make([]models.GoodsReceiptLineResult, 0, len(req.Lines)),
	}
	totalAmount := decimal.Zero

	// ---- Begin transaction ----
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			log.Printf("❌ GoodsReceipt panic recovered: %v", r)
		}
	}()

	// Create or reuse Invoice
	invoiceID := req.InvoiceID
	if invoiceID == "" {
		invoiceID = fmt.Sprintf("GR-%s", time.Now().Format("20060102-150405"))
	}

	now := time.Now()

	for i, line := range req.Lines {
		// --- 1. Load nomenclature ---
		var nom models.NomenclatureItem
		if err := tx.First(&nom, "id = ?", line.NomenclatureID).Error; err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("line %d: nomenclature %s not found: %w", i+1, line.NomenclatureID, err)
		}

		// --- 2. Resolve UOM conversion ---
		// КРИТИЧЕСКИ ВАЖНО: Если purchase_unit пустое, используем InboundUnitDisplay (например, "1 упак 400г")
		// вместо InboundUnit (например, "kg"), чтобы правильно найти правило конвертации
		purchaseUnitForConversion := line.PurchaseUnit
		if purchaseUnitForConversion == "" {
			// Приоритет: InboundUnitDisplay > InboundUnit
			if nom.InboundUnitDisplay != "" {
				purchaseUnitForConversion = nom.InboundUnitDisplay
				log.Printf("🔄 GoodsReceipt line %d (%s): purchase_unit пустое, использую InboundUnitDisplay='%s'",
					i+1, nom.Name, purchaseUnitForConversion)
			} else {
				purchaseUnitForConversion = nom.InboundUnit
				log.Printf("🔄 GoodsReceipt line %d (%s): purchase_unit пустое, использую InboundUnit='%s'",
					i+1, nom.Name, purchaseUnitForConversion)
			}
		}

		multiplier, baseUnit, err := s.resolveConversion(tx, line.NomenclatureID, purchaseUnitForConversion)
		if err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("line %d: UOM conversion error: %w", i+1, err)
		}

		log.Printf("✅ GoodsReceipt line %d (%s): multiplier=%.2f, baseUnit='%s', purchaseUnit='%s'",
			i+1, nom.Name, multiplier, baseUnit, purchaseUnitForConversion)

		// Заполняем purchase_unit для логов, если не был указан
		if line.PurchaseUnit == "" {
			line.PurchaseUnit = purchaseUnitForConversion
		}

		// --- 3. Convert to base units & compute unit cost ---
		// base_qty = purchase_qty × multiplier
		baseQty := line.PurchaseQty.Mul(multiplier)

		// unit_cost_base = unit_price / multiplier   (cost per 1 base_unit)
		if multiplier.IsZero() {
			tx.Rollback()
			return nil, fmt.Errorf("line %d: multiplier cannot be zero", i+1)
		}
		unitCostBase := line.UnitPrice.Div(multiplier)

		// line_total = purchase_qty × unit_price
		lineTotalCost := line.PurchaseQty.Mul(line.UnitPrice)
		totalAmount = totalAmount.Add(lineTotalCost)

		// --- 4. Upsert product_inventory with WAC (pessimistic lock) ---
		var inv models.ProductInventory
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("nomenclature_id = ? AND branch_id = ?", line.NomenclatureID, req.BranchID).
			First(&inv).Error

		openingBalance := decimal.Zero

		if err == gorm.ErrRecordNotFound {
			// First receipt for this product/branch
			inv = models.ProductInventory{
				NomenclatureID:  line.NomenclatureID,
				BranchID:        req.BranchID,
				QuantityOnHand:  baseQty,
				TotalCostValue:  lineTotalCost,
				WeightedAvgCost: unitCostBase,
				LastReceiptDate: &now,
			}
			if err := tx.Create(&inv).Error; err != nil {
				tx.Rollback()
				return nil, fmt.Errorf("line %d: failed to create inventory: %w", i+1, err)
			}
		} else if err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("line %d: inventory lock error: %w", i+1, err)
		} else {
			// WAC formula:
			//   new_total_cost = old_total_cost + incoming_total_cost
			//   new_qty        = old_qty + incoming_base_qty
			//   new_wac        = new_total_cost / new_qty
			openingBalance = inv.QuantityOnHand

			newTotalCost := inv.TotalCostValue.Add(lineTotalCost)
			newQty := inv.QuantityOnHand.Add(baseQty)

			var newWAC decimal.Decimal
			if newQty.IsZero() {
				newWAC = decimal.Zero
			} else {
				newWAC = newTotalCost.Div(newQty)
			}

			inv.QuantityOnHand = newQty
			inv.TotalCostValue = newTotalCost
			inv.WeightedAvgCost = newWAC
			inv.LastReceiptDate = &now

			if err := tx.Save(&inv).Error; err != nil {
				tx.Rollback()
				return nil, fmt.Errorf("line %d: failed to update inventory: %w", i+1, err)
			}
		}

		// --- 5. Write inventory_log ---
		wacAfter := inv.WeightedAvgCost
		logEntry := models.InventoryLog{
			NomenclatureID:  line.NomenclatureID,
			BranchID:        req.BranchID,
			TransactionType: "goods_receipt",
			ReferenceType:   "invoice",
			ReferenceID:     &invoiceID,
			OpeningBalance:  openingBalance,
			IncomingQty:     baseQty,
			OutgoingQty:     decimal.Zero,
			ClosingBalance:  inv.QuantityOnHand,
			UnitCost:        &unitCostBase,
			TotalCost:       &lineTotalCost,
			WACAfter:        &wacAfter,
			PurchaseQty:     &line.PurchaseQty,
			PurchaseUnit:    line.PurchaseUnit,
			ConversionUsed:  &multiplier,
			PerformedBy:     req.PerformedBy,
			Notes:           req.Notes,
		}
		if err := tx.Create(&logEntry).Error; err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("line %d: failed to write inventory log: %w", i+1, err)
		}

		// --- 6. Create StockBatch (for batch/expiry tracking) ---
		var expiryAt *time.Time
		if line.ExpiryDate != "" {
			if parsed, err := time.Parse("2006-01-02", line.ExpiryDate); err == nil {
				expiryAt = &parsed
			}
		}

		// CostPerUnit и last_price: stock_service считает стоимость батча как (remainingQty * CostPerUnit) / conversionFactor.
		// Для кг/л: CostPerUnit в ₽/кг (или ₽/л), conversionFactor = 1000. Для pcs (1 упак 400г): CostPerUnit = ₽/упак, conversionFactor = 400.
		var costPerInbound decimal.Decimal
		if nom.InboundUnit == "pcs" || nom.InboundUnit == "box" {
			costPerInbound = line.UnitPrice // цена за 1 закупочную единицу (упаковку/штуку)
		} else {
			baseToInbound := decimal.NewFromInt(1)
			if nom.BaseUnit == "g" && (nom.InboundUnit == "kg" || nom.InboundUnit == "кг") {
				baseToInbound = decimal.NewFromInt(1000)
			} else if nom.BaseUnit == "ml" && (nom.InboundUnit == "l" || nom.InboundUnit == "л") {
				baseToInbound = decimal.NewFromInt(1000)
			}
			costPerInbound = unitCostBase.Mul(baseToInbound)
		}

		batch := models.StockBatch{
			NomenclatureID:    line.NomenclatureID,
			BranchID:          req.BranchID,
			Quantity:          baseQty.InexactFloat64(),
			Unit:              baseUnit,
			CostPerUnit:       costPerInbound.InexactFloat64(),
			ExpiryAt:          expiryAt,
			Source:            "invoice",
			InvoiceID:         &invoiceID,
			RemainingQuantity: baseQty.InexactFloat64(),
		}
		if err := tx.Create(&batch).Error; err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("line %d: failed to create stock batch: %w", i+1, err)
		}

		// --- 7. Update last_price on nomenclature ---
		// Store price per inbound unit (backward compat)
		if err := tx.Model(&models.NomenclatureItem{}).
			Where("id = ?", line.NomenclatureID).
			Update("last_price", costPerInbound.InexactFloat64()).Error; err != nil {
			log.Printf("⚠️ GoodsReceipt: failed to update last_price for %s: %v", line.NomenclatureID, err)
		}

		// --- Build response detail ---
		resp.Details = append(resp.Details, models.GoodsReceiptLineResult{
			NomenclatureID:   line.NomenclatureID,
			NomenclatureName: nom.Name,
			PurchaseQty:      line.PurchaseQty,
			PurchaseUnit:     line.PurchaseUnit,
			BaseQty:          baseQty,
			BaseUnit:         baseUnit,
			UnitCostBase:     unitCostBase,
			LineTotalCost:    lineTotalCost,
			NewWAC:           inv.WeightedAvgCost,
			NewQtyOnHand:     inv.QuantityOnHand,
		})

		// --- 8. Warm Redis cache ---
		s.setStockCache(&inv, baseUnit)

		log.Printf("✅ GoodsReceipt line %d: %s — +%s %s (WAC: %s/%s, total on-hand: %s %s)",
			i+1, nom.Name,
			baseQty.StringFixed(2), baseUnit,
			inv.WeightedAvgCost.StringFixed(6), baseUnit,
			inv.QuantityOnHand.StringFixed(2), baseUnit)
	}

	// ---- Commit transaction ----
	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("goods receipt commit failed: %w", err)
	}

	resp.InvoiceID = invoiceID
	resp.LinesCreated = len(resp.Details)
	resp.TotalAmount = totalAmount

	log.Printf("✅ GoodsReceipt completed: invoice=%s, lines=%d, total=%.2f",
		invoiceID, resp.LinesCreated, totalAmount.InexactFloat64())

	return resp, nil
}

// ---------------------------------------------------------------------------
// KDS Depletion – triggered when an order is completed
// ---------------------------------------------------------------------------
// ProcessKDSDepletion looks up the recipe BOM, calculates total base_unit
// quantities, and subtracts from product_inventory using WAC for COGS.
// Uses SELECT … FOR UPDATE to prevent negative stock under high load.

func (s *InventoryService) ProcessKDSDepletion(req models.KDSDepletionRequest) error {
	// Load recipe with ingredients
	var recipe models.Recipe
	if err := s.db.Preload("Ingredients").Preload("Ingredients.Nomenclature").
		First(&recipe, "id = ?", req.RecipeID).Error; err != nil {
		return fmt.Errorf("recipe %s not found: %w", req.RecipeID, err)
	}

	if recipe.PortionSize <= 0 {
		return fmt.Errorf("invalid portion_size for recipe %s: %v", req.RecipeID, recipe.PortionSize)
	}

	// Number of portions to produce
	portions := req.Quantity.Div(decimal.NewFromFloat(recipe.PortionSize))

	performedBy := req.PerformedBy
	if performedBy == "" {
		performedBy = "kds-system"
	}

	// ---- Begin transaction ----
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	for _, ingredient := range recipe.Ingredients {
		if ingredient.NomenclatureID == nil {
			// Skip sub-recipe ingredients (they should be pre-produced)
			continue
		}

		nomID := *ingredient.NomenclatureID

		// Required qty in base_unit (ingredient.NetQuantity is per portion in base_unit)
		requiredQty := decimal.NewFromFloat(ingredient.NetQuantity).Mul(portions)

		// Lock inventory row
		var inv models.ProductInventory
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("nomenclature_id = ? AND branch_id = ?", nomID, req.BranchID).
			First(&inv).Error
		if err != nil {
			tx.Rollback()
			ingredientName := nomID
			if ingredient.Nomenclature != nil {
				ingredientName = ingredient.Nomenclature.Name
			}
			return fmt.Errorf("ingredient '%s' has no inventory record at branch %s: %w",
				ingredientName, req.BranchID, err)
		}

		// ---- Negative stock guard ----
		if inv.QuantityOnHand.LessThan(requiredQty) {
			tx.Rollback()
			ingredientName := nomID
			if ingredient.Nomenclature != nil {
				ingredientName = ingredient.Nomenclature.Name
			}
			return fmt.Errorf("❌ insufficient stock for '%s': need %s, have %s %s",
				ingredientName,
				requiredQty.StringFixed(4),
				inv.QuantityOnHand.StringFixed(4),
				ingredient.Unit)
		}

		openingBalance := inv.QuantityOnHand

		// COGS = outgoing_qty × WAC
		cogsCost := requiredQty.Mul(inv.WeightedAvgCost)

		// Update inventory
		inv.QuantityOnHand = inv.QuantityOnHand.Sub(requiredQty)
		inv.TotalCostValue = inv.TotalCostValue.Sub(cogsCost)
		now := time.Now()
		inv.LastDepletionDate = &now
		// WAC does NOT change on depletion

		if err := tx.Save(&inv).Error; err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to update inventory for %s: %w", nomID, err)
		}

		// Write inventory_log
		wac := inv.WeightedAvgCost
		logEntry := models.InventoryLog{
			NomenclatureID:  nomID,
			BranchID:        req.BranchID,
			TransactionType: "kds_depletion",
			ReferenceType:   "order",
			ReferenceID:     ptrString(req.OrderID),
			OpeningBalance:  openingBalance,
			IncomingQty:     decimal.Zero,
			OutgoingQty:     requiredQty,
			ClosingBalance:  inv.QuantityOnHand,
			UnitCost:        &wac,
			TotalCost:       &cogsCost,
			WACAfter:        &wac,
			PerformedBy:     performedBy,
			Notes:           fmt.Sprintf("KDS depletion: recipe=%s, order=%s", req.RecipeID, req.OrderID),
		}
		if err := tx.Create(&logEntry).Error; err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to write inventory log for %s: %w", nomID, err)
		}

		// Also debit from StockBatch (FEFO for expiry tracking)
		if err := s.debitBatchesFEFO(tx, nomID, req.BranchID, requiredQty, "sale", req.OrderID, performedBy, ingredient.Unit); err != nil {
			tx.Rollback()
			return err
		}

		// Warm Redis cache
		baseUnit := ingredient.Unit
		if ingredient.Nomenclature != nil {
			baseUnit = ingredient.Nomenclature.BaseUnit
		}
		s.setStockCache(&inv, baseUnit)
	}

	if err := tx.Commit().Error; err != nil {
		return fmt.Errorf("KDS depletion commit failed: %w", err)
	}

	log.Printf("✅ KDS depletion: recipe=%s, qty=%s, branch=%s, order=%s",
		recipe.Name, req.Quantity.String(), req.BranchID, req.OrderID)

	return nil
}

// debitBatchesFEFO subtracts from StockBatch rows using First-Expired-First-Out.
func (s *InventoryService) debitBatchesFEFO(tx *gorm.DB, nomenclatureID, branchID string, qty decimal.Decimal, movementType, sourceID, performedBy, unit string) error {
	var batches []models.StockBatch
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("nomenclature_id = ? AND branch_id = ? AND remaining_quantity > 0 AND is_expired = false AND deleted_at IS NULL",
			nomenclatureID, branchID).
		Order("COALESCE(expiry_at, '9999-12-31'::timestamp) ASC, created_at ASC").
		Find(&batches).Error; err != nil {
		return fmt.Errorf("FEFO batch query error: %w", err)
	}

	remaining := qty
	for i := range batches {
		if remaining.LessThanOrEqual(decimal.Zero) {
			break
		}
		batch := &batches[i]
		batchRemaining := decimal.NewFromFloat(batch.RemainingQuantity)

		deduct := remaining
		if batchRemaining.LessThan(deduct) {
			deduct = batchRemaining
		}

		// Create stock movement for audit
		movement := models.StockMovement{
			StockBatchID:      &batch.ID,
			NomenclatureID:    nomenclatureID,
			BranchID:          branchID,
			Quantity:          -deduct.InexactFloat64(),
			Unit:              unit,
			MovementType:      movementType,
			SourceReferenceID: ptrString(sourceID),
			PerformedBy:       performedBy,
			Notes:             "Auto-deduction via InventoryService (FEFO)",
		}
		if err := tx.Create(&movement).Error; err != nil {
			return fmt.Errorf("stock movement create error: %w", err)
		}

		batch.RemainingQuantity -= deduct.InexactFloat64()
		if err := tx.Model(batch).Update("remaining_quantity", batch.RemainingQuantity).Error; err != nil {
			return fmt.Errorf("batch update error: %w", err)
		}

		remaining = remaining.Sub(deduct)
	}

	if remaining.GreaterThan(decimal.Zero) {
		log.Printf("⚠️ FEFO: %s remaining after all batches exhausted for %s at branch %s",
			remaining.StringFixed(4), nomenclatureID, branchID)
	}

	return nil
}

// ---------------------------------------------------------------------------
// Product UOM Conversion CRUD
// ---------------------------------------------------------------------------

func (s *InventoryService) CreateProductConversion(conv *models.ProductUoMConversion) error {
	return s.db.Create(conv).Error
}

func (s *InventoryService) GetProductConversions(nomenclatureID string) ([]models.ProductUoMConversion, error) {
	var convs []models.ProductUoMConversion
	err := s.db.Where("nomenclature_id = ? AND deleted_at IS NULL", nomenclatureID).
		Order("is_default DESC, created_at ASC").
		Find(&convs).Error
	return convs, err
}

func (s *InventoryService) UpdateProductConversion(id string, updates map[string]interface{}) error {
	return s.db.Model(&models.ProductUoMConversion{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(updates).Error
}

func (s *InventoryService) DeleteProductConversion(id string) error {
	return s.db.Where("id = ?", id).Delete(&models.ProductUoMConversion{}).Error
}

// ---------------------------------------------------------------------------
// Inventory Ledger read helpers
// ---------------------------------------------------------------------------

// GetProductInventory returns the live stock position for a branch.
func (s *InventoryService) GetProductInventory(branchID string) ([]map[string]interface{}, error) {
	var inventories []models.ProductInventory
	query := s.db.Preload("Nomenclature")
	if branchID != "" && branchID != "all" {
		query = query.Where("branch_id = ?", branchID)
	}
	if err := query.Find(&inventories).Error; err != nil {
		return nil, err
	}

	result := make([]map[string]interface{}, 0, len(inventories))
	for _, inv := range inventories {
		entry := map[string]interface{}{
			"id":                  inv.ID,
			"nomenclature_id":     inv.NomenclatureID,
			"branch_id":           inv.BranchID,
			"quantity_on_hand":    inv.QuantityOnHand.StringFixed(4),
			"total_cost_value":    inv.TotalCostValue.StringFixed(4),
			"weighted_avg_cost":   inv.WeightedAvgCost.StringFixed(6),
			"last_receipt_date":   inv.LastReceiptDate,
			"last_depletion_date": inv.LastDepletionDate,
		}
		if inv.Nomenclature != nil {
			entry["product_name"] = inv.Nomenclature.Name
			entry["base_unit"] = inv.Nomenclature.BaseUnit
			entry["inbound_unit"] = inv.Nomenclature.InboundUnit
			entry["sku"] = inv.Nomenclature.SKU
			entry["category_name"] = inv.Nomenclature.CategoryName
		}
		result = append(result, entry)
	}
	return result, nil
}

// GetInventoryLog returns transaction history with pagination.
func (s *InventoryService) GetInventoryLog(branchID, nomenclatureID, txnType string, limit, offset int) ([]models.InventoryLog, int64, error) {
	query := s.db.Model(&models.InventoryLog{}).Preload("Nomenclature")
	if branchID != "" && branchID != "all" {
		query = query.Where("branch_id = ?", branchID)
	}
	if nomenclatureID != "" {
		query = query.Where("nomenclature_id = ?", nomenclatureID)
	}
	if txnType != "" {
		query = query.Where("transaction_type = ?", txnType)
	}

	var total int64
	query.Count(&total)

	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	var logs []models.InventoryLog
	err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&logs).Error
	return logs, total, err
}

// ---------------------------------------------------------------------------
// Batch stock check – used by KDS before accepting an order
// ---------------------------------------------------------------------------

// CheckRecipeStock verifies whether enough ingredients are available.
// Returns nil if OK, or a descriptive error listing shortages.
func (s *InventoryService) CheckRecipeStock(recipeID, branchID string, quantity decimal.Decimal) error {
	var recipe models.Recipe
	if err := s.db.Preload("Ingredients").Preload("Ingredients.Nomenclature").
		First(&recipe, "id = ?", recipeID).Error; err != nil {
		return fmt.Errorf("recipe not found: %w", err)
	}

	if recipe.PortionSize <= 0 {
		return fmt.Errorf("invalid portion_size: %v", recipe.PortionSize)
	}

	portions := quantity.Div(decimal.NewFromFloat(recipe.PortionSize))
	var shortages []string

	for _, ing := range recipe.Ingredients {
		if ing.NomenclatureID == nil {
			continue
		}
		required := decimal.NewFromFloat(ing.NetQuantity).Mul(portions)

		var inv models.ProductInventory
		err := s.db.Where("nomenclature_id = ? AND branch_id = ?", *ing.NomenclatureID, branchID).First(&inv).Error
		if err != nil {
			name := *ing.NomenclatureID
			if ing.Nomenclature != nil {
				name = ing.Nomenclature.Name
			}
			shortages = append(shortages, fmt.Sprintf("'%s': no inventory record", name))
			continue
		}

		if inv.QuantityOnHand.LessThan(required) {
			name := *ing.NomenclatureID
			if ing.Nomenclature != nil {
				name = ing.Nomenclature.Name
			}
			shortages = append(shortages, fmt.Sprintf("'%s': need %s, have %s",
				name, required.StringFixed(2), inv.QuantityOnHand.StringFixed(2)))
		}
	}

	if len(shortages) > 0 {
		return fmt.Errorf("insufficient stock:\n  %s", joinStrings(shortages, "\n  "))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Manual Adjustment
// ---------------------------------------------------------------------------

func (s *InventoryService) AdjustStock(nomenclatureID, branchID string, adjustmentQty decimal.Decimal, reason, performedBy string) error {
	tx := s.db.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()

	var inv models.ProductInventory
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("nomenclature_id = ? AND branch_id = ?", nomenclatureID, branchID).
		First(&inv).Error

	if err == gorm.ErrRecordNotFound && adjustmentQty.GreaterThan(decimal.Zero) {
		// Create new inventory for positive adjustment
		inv = models.ProductInventory{
			NomenclatureID:  nomenclatureID,
			BranchID:        branchID,
			QuantityOnHand:  adjustmentQty,
			TotalCostValue:  decimal.Zero,
			WeightedAvgCost: decimal.Zero,
		}
		if err := tx.Create(&inv).Error; err != nil {
			tx.Rollback()
			return err
		}
	} else if err != nil {
		tx.Rollback()
		return err
	} else {
		newQty := inv.QuantityOnHand.Add(adjustmentQty)
		if newQty.LessThan(decimal.Zero) {
			tx.Rollback()
			return fmt.Errorf("adjustment would result in negative stock: %s", newQty.StringFixed(4))
		}
		inv.QuantityOnHand = newQty
		// Adjust total cost proportionally
		if adjustmentQty.LessThan(decimal.Zero) {
			costRemoved := adjustmentQty.Abs().Mul(inv.WeightedAvgCost)
			inv.TotalCostValue = inv.TotalCostValue.Sub(costRemoved)
		}
		if err := tx.Save(&inv).Error; err != nil {
			tx.Rollback()
			return err
		}
	}

	// Write log
	opening := inv.QuantityOnHand.Sub(adjustmentQty)
	incoming := decimal.Zero
	outgoing := decimal.Zero
	if adjustmentQty.GreaterThan(decimal.Zero) {
		incoming = adjustmentQty
	} else {
		outgoing = adjustmentQty.Abs()
	}

	wac := inv.WeightedAvgCost
	logEntry := models.InventoryLog{
		NomenclatureID:  nomenclatureID,
		BranchID:        branchID,
		TransactionType: "adjustment",
		ReferenceType:   "manual",
		OpeningBalance:  opening,
		IncomingQty:     incoming,
		OutgoingQty:     outgoing,
		ClosingBalance:  inv.QuantityOnHand,
		WACAfter:        &wac,
		PerformedBy:     performedBy,
		Notes:           reason,
	}
	if err := tx.Create(&logEntry).Error; err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Warm cache
	var nom models.NomenclatureItem
	s.db.Select("base_unit").Where("id = ?", nomenclatureID).First(&nom)
	s.setStockCache(&inv, nom.BaseUnit)

	return nil
}

// ---------------------------------------------------------------------------
// Invalidate Redis cache for a branch (e.g. after bulk import)
// ---------------------------------------------------------------------------

func (s *InventoryService) InvalidateStockCache(branchID string) {
	if s.redis == nil {
		return
	}
	pattern := redisStockKeyPrefix + branchID + ":*"
	keys, err := s.redis.Keys(pattern)
	if err != nil {
		log.Printf("⚠️ InvalidateStockCache: keys error: %v", err)
		return
	}
	for _, key := range keys {
		_ = s.redis.Delete(key)
	}
	log.Printf("🗑️ Invalidated %d stock cache keys for branch %s", len(keys), branchID)
}

// ---------------------------------------------------------------------------
// Sync: rebuild product_inventory from stock_batches (one-time migration helper)
// ---------------------------------------------------------------------------

func (s *InventoryService) RebuildInventoryFromBatches(branchID string) error {
	type aggregated struct {
		NomenclatureID string  `gorm:"column:nomenclature_id"`
		BranchID       string  `gorm:"column:branch_id"`
		TotalQty       float64 `gorm:"column:total_qty"`
	}

	var rows []aggregated
	err := s.db.Raw(`
		SELECT nomenclature_id, branch_id, 
		       COALESCE(SUM(remaining_quantity), 0) as total_qty
		FROM stock_batches
		WHERE deleted_at IS NULL AND is_expired = false AND remaining_quantity > 0
		  AND (? = '' OR branch_id = ?)
		GROUP BY nomenclature_id, branch_id
	`, branchID, branchID).Scan(&rows).Error
	if err != nil {
		return fmt.Errorf("rebuild query error: %w", err)
	}

	ctx := context.Background()
	_ = ctx

	for _, row := range rows {
		qty := decimal.NewFromFloat(row.TotalQty)

		// Calculate WAC from batch-level cost data
		type costAgg struct {
			TotalCostValue float64 `gorm:"column:total_cost_value"`
		}
		var ca costAgg
		s.db.Raw(`
			SELECT COALESCE(SUM(remaining_quantity * cost_per_unit), 0) as total_cost_value
			FROM stock_batches
			WHERE nomenclature_id = ? AND branch_id = ? 
			  AND deleted_at IS NULL AND is_expired = false AND remaining_quantity > 0
		`, row.NomenclatureID, row.BranchID).Scan(&ca)

		totalCost := decimal.NewFromFloat(ca.TotalCostValue)
		wac := decimal.Zero
		if !qty.IsZero() {
			wac = totalCost.Div(qty)
		}

		// Upsert
		var inv models.ProductInventory
		err := s.db.Where("nomenclature_id = ? AND branch_id = ?", row.NomenclatureID, row.BranchID).First(&inv).Error
		if err == gorm.ErrRecordNotFound {
			inv = models.ProductInventory{
				NomenclatureID:  row.NomenclatureID,
				BranchID:        row.BranchID,
				QuantityOnHand:  qty,
				TotalCostValue:  totalCost,
				WeightedAvgCost: wac,
			}
			s.db.Create(&inv)
		} else if err == nil {
			inv.QuantityOnHand = qty
			inv.TotalCostValue = totalCost
			inv.WeightedAvgCost = wac
			s.db.Save(&inv)
		}
	}

	log.Printf("✅ Rebuilt product_inventory: %d rows for branch %s", len(rows), branchID)
	return nil
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func ptrString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func joinStrings(ss []string, sep string) string {
	result := ""
	for i, s := range ss {
		if i > 0 {
			result += sep
		}
		result += s
	}
	return result
}
