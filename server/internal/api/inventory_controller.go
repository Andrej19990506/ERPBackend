package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/services"
)

// InventoryController handles the new Inventory & UOM endpoints
type InventoryController struct {
	inventoryService *services.InventoryService
}

// NewInventoryController creates a new InventoryController
func NewInventoryController(svc *services.InventoryService) *InventoryController {
	return &InventoryController{inventoryService: svc}
}

// ============================================================================
// Goods Receipt
// ============================================================================

// ProcessGoodsReceipt handles POST /api/v1/inventory/goods-receipt
// Accepts bulk purchase quantities, applies UOM conversion, computes WAC,
// updates Redis cache, and persists to Postgres.
func (ic *InventoryController) ProcessGoodsReceipt(c *gin.Context) {
	var req models.GoodsReceiptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"details": err.Error(),
		})
		return
	}

	resp, err := ic.inventoryService.ProcessGoodsReceipt(req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Goods receipt processing failed",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ============================================================================
// KDS Depletion
// ============================================================================

// ProcessKDSDepletion handles POST /api/v1/inventory/kds-depletion
// Triggered when a KDS order is completed. Looks up recipe BOM and
// subtracts ingredients from inventory using WAC for COGS.
func (ic *InventoryController) ProcessKDSDepletion(c *gin.Context) {
	var req models.KDSDepletionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "Invalid request payload",
			"details": err.Error(),
		})
		return
	}

	if err := ic.inventoryService.ProcessKDSDepletion(req); err != nil {
		c.JSON(http.StatusConflict, gin.H{
			"error":   "KDS depletion failed",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "KDS depletion processed successfully",
	})
}

// ============================================================================
// Stock Check (pre-order validation)
// ============================================================================

// CheckRecipeStock handles POST /api/v1/inventory/check-stock
// Returns 200 if enough stock, 409 Conflict if shortages exist.
func (ic *InventoryController) CheckRecipeStock(c *gin.Context) {
	var req struct {
		RecipeID string          `json:"recipe_id" binding:"required"`
		Quantity decimal.Decimal `json:"quantity" binding:"required"`
		BranchID string          `json:"branch_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := ic.inventoryService.CheckRecipeStock(req.RecipeID, req.BranchID, req.Quantity); err != nil {
		c.JSON(http.StatusConflict, gin.H{
			"available": false,
			"details":   err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"available": true})
}

// ============================================================================
// Product Inventory Ledger (WAC view)
// ============================================================================

// GetProductInventory handles GET /api/v1/inventory/ledger?branch_id=xxx
func (ic *InventoryController) GetProductInventory(c *gin.Context) {
	branchID := c.DefaultQuery("branch_id", "all")

	items, err := ic.inventoryService.GetProductInventory(branchID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to fetch inventory",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items": items,
		"count": len(items),
	})
}

// ============================================================================
// Inventory Transaction Log
// ============================================================================

// GetInventoryLog handles GET /api/v1/inventory/log?branch_id=&nomenclature_id=&type=&limit=&offset=
func (ic *InventoryController) GetInventoryLog(c *gin.Context) {
	branchID := c.DefaultQuery("branch_id", "")
	nomenclatureID := c.DefaultQuery("nomenclature_id", "")
	txnType := c.DefaultQuery("type", "")

	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	logs, total, err := ic.inventoryService.GetInventoryLog(branchID, nomenclatureID, txnType, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to fetch inventory log",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"logs":   logs,
		"count":  len(logs),
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// ============================================================================
// Stock Adjustment
// ============================================================================

// AdjustStock handles POST /api/v1/inventory/adjust
func (ic *InventoryController) AdjustStock(c *gin.Context) {
	var req struct {
		NomenclatureID string          `json:"nomenclature_id" binding:"required"`
		BranchID       string          `json:"branch_id" binding:"required"`
		AdjustmentQty  decimal.Decimal `json:"adjustment_qty" binding:"required"` // positive=add, negative=remove
		Reason         string          `json:"reason" binding:"required"`
		PerformedBy    string          `json:"performed_by" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := ic.inventoryService.AdjustStock(req.NomenclatureID, req.BranchID, req.AdjustmentQty, req.Reason, req.PerformedBy); err != nil {
		c.JSON(http.StatusConflict, gin.H{
			"error":   "Adjustment failed",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Stock adjusted successfully"})
}

// ============================================================================
// Product UOM Conversions CRUD
// ============================================================================

// CreateProductConversion handles POST /api/v1/inventory/uom-conversions
func (ic *InventoryController) CreateProductConversion(c *gin.Context) {
	var conv models.ProductUoMConversion
	if err := c.ShouldBindJSON(&conv); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := ic.inventoryService.CreateProductConversion(&conv); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to create conversion",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusCreated, conv)
}

// GetProductConversions handles GET /api/v1/inventory/uom-conversions?nomenclature_id=xxx
func (ic *InventoryController) GetProductConversions(c *gin.Context) {
	nomenclatureID := c.Query("nomenclature_id")
	if nomenclatureID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nomenclature_id is required"})
		return
	}

	convs, err := ic.inventoryService.GetProductConversions(nomenclatureID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to fetch conversions",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"conversions": convs,
		"count":       len(convs),
	})
}

// UpdateProductConversion handles PUT /api/v1/inventory/uom-conversions/:id
func (ic *InventoryController) UpdateProductConversion(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "conversion ID required"})
		return
	}

	var updates map[string]interface{}
	if err := c.ShouldBindJSON(&updates); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := ic.inventoryService.UpdateProductConversion(id, updates); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to update conversion",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Conversion updated"})
}

// DeleteProductConversion handles DELETE /api/v1/inventory/uom-conversions/:id
func (ic *InventoryController) DeleteProductConversion(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "conversion ID required"})
		return
	}

	if err := ic.inventoryService.DeleteProductConversion(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to delete conversion",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Conversion deleted"})
}

// ============================================================================
// Cache / Sync utilities
// ============================================================================

// GetCachedStock handles GET /api/v1/inventory/cached-stock?branch_id=&nomenclature_id=
// Returns instant stock from Redis (fallback to Postgres).
func (ic *InventoryController) GetCachedStock(c *gin.Context) {
	branchID := c.Query("branch_id")
	nomenclatureID := c.Query("nomenclature_id")
	if branchID == "" || nomenclatureID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "branch_id and nomenclature_id are required"})
		return
	}

	entry, err := ic.inventoryService.GetStockFromCache(branchID, nomenclatureID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":   "Stock not found",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, entry)
}

// RebuildInventory handles POST /api/v1/inventory/rebuild?branch_id=
// One-time helper to sync product_inventory from stock_batches.
func (ic *InventoryController) RebuildInventory(c *gin.Context) {
	branchID := c.DefaultQuery("branch_id", "")

	if err := ic.inventoryService.RebuildInventoryFromBatches(branchID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Rebuild failed",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Inventory rebuilt from batches"})
}

// InvalidateCache handles POST /api/v1/inventory/invalidate-cache?branch_id=
func (ic *InventoryController) InvalidateCache(c *gin.Context) {
	branchID := c.Query("branch_id")
	if branchID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "branch_id is required"})
		return
	}

	ic.inventoryService.InvalidateStockCache(branchID)

	c.JSON(http.StatusOK, gin.H{"message": "Cache invalidated"})
}
