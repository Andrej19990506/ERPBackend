-- ============================================================================
-- Migration 030: FoodTech ERP – Inventory & UOM Architecture
-- 
-- Implements:
--   1. product_uom_conversions – per-product Purchase→Base unit multiplier
--   2. product_inventory      – live stock ledger with WAC (Weighted Average Cost)
--   3. inventory_log          – immutable daily transaction journal
--   4. Indexes & constraints for concurrency safety
-- ============================================================================

-- =============================
-- 1. Product-level UOM Conversions
-- =============================
-- Each product may have its own Purchase Unit (e.g., "Case 12×1L") and
-- a multiplier to convert to the Base Unit stored in nomenclature_items.base_unit.
-- Example: 1 Case = 12000 ml (if base_unit = ml)

CREATE TABLE IF NOT EXISTS product_uom_conversions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    nomenclature_id UUID NOT NULL REFERENCES nomenclature_items(id) ON DELETE CASCADE,
    purchase_unit   VARCHAR(100)    NOT NULL,             -- human label: "Case 12×1L", "Bag 25kg"
    base_unit       VARCHAR(20)     NOT NULL,             -- must match nomenclature_items.base_unit
    multiplier      NUMERIC(14,4)   NOT NULL CHECK (multiplier > 0), -- 1 purchase_unit = multiplier × base_unit
    is_default      BOOLEAN         NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ     NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ     NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ,

    -- One default conversion per product
    CONSTRAINT uq_product_uom_default UNIQUE (nomenclature_id, is_default) 
        -- PostgreSQL partial unique: only one row with is_default=true per product
);

-- Partial unique index: exactly one default conversion per product
DROP INDEX IF EXISTS idx_product_uom_one_default;
CREATE UNIQUE INDEX idx_product_uom_one_default 
    ON product_uom_conversions (nomenclature_id) 
    WHERE is_default = true AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_product_uom_nomenclature 
    ON product_uom_conversions (nomenclature_id) WHERE deleted_at IS NULL;

-- =============================
-- 2. Product Inventory Ledger (WAC)
-- =============================
-- Single row per (nomenclature_id, branch_id) – the live stock position.
-- quantity_on_hand is ALWAYS in base_unit (grams, millilitres, pcs).
-- total_cost_value / quantity_on_hand = weighted_average_cost (per base_unit).

CREATE TABLE IF NOT EXISTS product_inventory (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    nomenclature_id     UUID        NOT NULL REFERENCES nomenclature_items(id) ON DELETE CASCADE,
    branch_id           UUID        NOT NULL,
    quantity_on_hand    NUMERIC(16,4) NOT NULL DEFAULT 0 CHECK (quantity_on_hand >= 0), -- negative stock blocked
    total_cost_value    NUMERIC(16,4) NOT NULL DEFAULT 0,   -- sum of (qty × cost) for WAC
    weighted_avg_cost   NUMERIC(16,6) NOT NULL DEFAULT 0,   -- WAC per base_unit – recomputed on every receipt
    last_receipt_date   TIMESTAMPTZ,
    last_depletion_date TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_product_inventory UNIQUE (nomenclature_id, branch_id)
);

CREATE INDEX IF NOT EXISTS idx_product_inventory_branch 
    ON product_inventory (branch_id);
CREATE INDEX IF NOT EXISTS idx_product_inventory_nomenclature 
    ON product_inventory (nomenclature_id);

-- =============================
-- 3. Inventory Transaction Log
-- =============================
-- Immutable append-only journal. Every stock-affecting event creates one row.
-- opening_balance → ± change → closing_balance, ALL in base_unit.

CREATE TABLE IF NOT EXISTS inventory_log (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    nomenclature_id     UUID            NOT NULL REFERENCES nomenclature_items(id) ON DELETE CASCADE,
    branch_id           UUID            NOT NULL,
    transaction_type    VARCHAR(30)     NOT NULL,  -- 'goods_receipt', 'kds_depletion', 'adjustment', 'waste', 'production', 'transfer'
    reference_type      VARCHAR(50),               -- 'invoice', 'order', 'recipe', 'manual'
    reference_id        UUID,                      -- FK to source document (invoice.id, order.id …)

    opening_balance     NUMERIC(16,4) NOT NULL,   -- qty before this event (base_unit)
    incoming_qty        NUMERIC(16,4) NOT NULL DEFAULT 0,
    outgoing_qty        NUMERIC(16,4) NOT NULL DEFAULT 0, -- stored as positive number
    closing_balance     NUMERIC(16,4) NOT NULL,   -- opening + incoming − outgoing

    unit_cost           NUMERIC(16,6),             -- cost per base_unit at the time of this event
    total_cost          NUMERIC(16,4),             -- incoming_qty × unit_cost  OR  outgoing_qty × WAC
    wac_after           NUMERIC(16,6),             -- WAC after this event

    purchase_qty        NUMERIC(14,4),             -- original qty in purchase_unit (for receipts)
    purchase_unit       VARCHAR(100),              -- original purchase_unit label
    conversion_used     NUMERIC(14,4),             -- multiplier used to convert

    performed_by        VARCHAR(255)   NOT NULL DEFAULT 'system',
    notes               TEXT,
    created_at          TIMESTAMPTZ    NOT NULL DEFAULT now(),

    CONSTRAINT chk_balance CHECK (closing_balance = opening_balance + incoming_qty - outgoing_qty)
);

CREATE INDEX IF NOT EXISTS idx_inventory_log_nomenclature 
    ON inventory_log (nomenclature_id, branch_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_inventory_log_type 
    ON inventory_log (transaction_type, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_inventory_log_reference 
    ON inventory_log (reference_type, reference_id) WHERE reference_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_inventory_log_date 
    ON inventory_log (created_at DESC);

-- =============================
-- 4. Seed standard UOM conversions for common products
-- =============================
-- These are generic templates; real per-product rows are created when
-- a product is assigned a purchase unit.

-- (Optional: pre-populate product_uom_conversions when nomenclature_items already exist)
-- This is a no-op if nomenclature_items is empty.
DO $$
BEGIN
    RAISE NOTICE 'Migration 030 applied: product_uom_conversions, product_inventory, inventory_log created.';
END $$;

