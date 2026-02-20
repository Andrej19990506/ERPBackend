-- Migration: Add inbound_unit_display field to nomenclature_items
-- Date: 2026-02-13
-- Purpose: Store display unit for inbound/purchase operations (e.g., "1 упак 400г", "ведро 10кг")

-- Add inbound_unit_display column
ALTER TABLE nomenclature_items 
ADD COLUMN IF NOT EXISTS inbound_unit_display VARCHAR(255);

-- Add comment
COMMENT ON COLUMN nomenclature_items.inbound_unit_display IS 'Единица закупки для отображения в UI (например: "1 упак 400г", "ведро 10кг", "1 кг")';

-- Update existing records: populate inbound_unit_display from inbound_unit for existing items
-- For items without UoM rules, use the normalized inbound_unit
UPDATE nomenclature_items 
SET inbound_unit_display = inbound_unit
WHERE inbound_unit_display IS NULL OR inbound_unit_display = '';

-- For items with UoM rules in supplier catalog, update from InputUOM
UPDATE nomenclature_items AS ni
SET inbound_unit_display = ucr.input_uom
FROM supplier_catalog_items AS sci
JOIN uom_conversion_rules AS ucr ON ucr.id = sci.uom_rule_id
WHERE ni.id = sci.nomenclature_id
  AND ucr.deleted_at IS NULL
  AND sci.deleted_at IS NULL
  AND (ni.inbound_unit_display IS NULL OR ni.inbound_unit_display = '' OR ni.inbound_unit_display = ni.inbound_unit);

-- Create index for faster queries when filtering by display unit
CREATE INDEX IF NOT EXISTS idx_nomenclature_inbound_unit_display 
ON nomenclature_items(inbound_unit_display)
WHERE inbound_unit_display IS NOT NULL;

