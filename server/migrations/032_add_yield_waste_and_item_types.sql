-- 032_add_yield_waste_and_item_types.sql
-- Добавление поддержки учета потерь и типизации товаров по модели iiko/StoreHouse

-- ================================================
-- ЧАСТЬ 1: Добавление типизации товаров
-- ================================================

-- Добавляем тип товара (сырье, полуфабрикат, готовое изделие)
DO $$ BEGIN
    ALTER TABLE nomenclature_items ADD COLUMN IF NOT EXISTS item_type VARCHAR(20) DEFAULT 'RAW';
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Добавляем флаг наличия рецепта
DO $$ BEGIN
    ALTER TABLE nomenclature_items ADD COLUMN IF NOT EXISTS has_recipe BOOLEAN DEFAULT FALSE;
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Создаем CHECK constraint для item_type
DO $$ BEGIN
    ALTER TABLE nomenclature_items DROP CONSTRAINT IF EXISTS check_item_type;
    ALTER TABLE nomenclature_items ADD CONSTRAINT check_item_type 
        CHECK (item_type IN ('RAW', 'SEMI_FINISHED', 'FINISHED'));
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

-- Индекс для быстрого поиска по типу товара
CREATE INDEX IF NOT EXISTS idx_nomenclature_items_item_type ON nomenclature_items(item_type);

-- ================================================
-- ЧАСТЬ 2: Добавление учета потерь (Yield/Waste)
-- ================================================

-- Добавляем поля для учета брутто и нетто веса
DO $$ BEGIN
    ALTER TABLE nomenclature_items ADD COLUMN IF NOT EXISTS gross_weight DECIMAL(12, 3);
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

DO $$ BEGIN
    ALTER TABLE nomenclature_items ADD COLUMN IF NOT EXISTS net_weight DECIMAL(12, 3);
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Процент выхода (yield) = (нетто / брутто) * 100
DO $$ BEGIN
    ALTER TABLE nomenclature_items ADD COLUMN IF NOT EXISTS yield_percentage DECIMAL(5, 2) DEFAULT 100.00;
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Комментарии к полям номенклатуры
COMMENT ON COLUMN nomenclature_items.item_type IS 'Тип товара: RAW (сырье), SEMI_FINISHED (полуфабрикат), FINISHED (готовое изделие)';
COMMENT ON COLUMN nomenclature_items.has_recipe IS 'Флаг наличия рецепта (TRUE для полуфабрикатов и готовых изделий)';
COMMENT ON COLUMN nomenclature_items.gross_weight IS 'Вес брутто (до обработки/очистки) в граммах';
COMMENT ON COLUMN nomenclature_items.net_weight IS 'Вес нетто (после обработки/очистки) в граммах';
COMMENT ON COLUMN nomenclature_items.yield_percentage IS 'Процент выхода: (нетто / брутто) * 100';

-- ================================================
-- ЧАСТЬ 3: Улучшение таблицы recipe_ingredients
-- ================================================

-- Добавляем количество брутто (до потерь)
DO $$ BEGIN
    ALTER TABLE recipe_ingredients ADD COLUMN IF NOT EXISTS gross_quantity DECIMAL(15, 6);
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Переименовываем quantity в net_quantity для ясности
DO $$ BEGIN
    ALTER TABLE recipe_ingredients RENAME COLUMN quantity TO net_quantity;
EXCEPTION
    WHEN undefined_column THEN
        -- Если переименование не удалось, добавляем net_quantity
        ALTER TABLE recipe_ingredients ADD COLUMN IF NOT EXISTS net_quantity DECIMAL(15, 6);
END $$;

-- Добавляем процент потерь для каждого ингредиента
DO $$ BEGIN
    ALTER TABLE recipe_ingredients ADD COLUMN IF NOT EXISTS waste_percentage DECIMAL(5, 2) DEFAULT 0.00;
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Добавляем уровень вложенности для оптимизации запросов
DO $$ BEGIN
    ALTER TABLE recipe_ingredients ADD COLUMN IF NOT EXISTS nesting_level INTEGER DEFAULT 0;
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Добавляем порядок сортировки
DO $$ BEGIN
    ALTER TABLE recipe_ingredients ADD COLUMN IF NOT EXISTS sort_order INTEGER DEFAULT 0;
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Примечания по обработке
DO $$ BEGIN
    ALTER TABLE recipe_ingredients ADD COLUMN IF NOT EXISTS processing_notes TEXT;
EXCEPTION
    WHEN duplicate_column THEN NULL;
END $$;

-- Индексы для оптимизации
CREATE INDEX IF NOT EXISTS idx_recipe_ingredients_nesting_level ON recipe_ingredients(nesting_level);
CREATE INDEX IF NOT EXISTS idx_recipe_ingredients_sort_order ON recipe_ingredients(recipe_id, sort_order);

-- Комментарии к полям ингредиентов
COMMENT ON COLUMN recipe_ingredients.gross_quantity IS 'Количество брутто (до обработки/потерь) в базовых единицах';
COMMENT ON COLUMN recipe_ingredients.net_quantity IS 'Количество нетто (после обработки/потерь) в базовых единицах';
COMMENT ON COLUMN recipe_ingredients.waste_percentage IS 'Процент потерь при обработке: (брутто - нетто) / брутто * 100';
COMMENT ON COLUMN recipe_ingredients.nesting_level IS 'Уровень вложенности: 0=прямой ингредиент, 1=ингредиент полуфабриката и т.д.';
COMMENT ON COLUMN recipe_ingredients.sort_order IS 'Порядок сортировки ингредиентов в рецепте';
COMMENT ON COLUMN recipe_ingredients.processing_notes IS 'Примечания по обработке ингредиента (очистка, нарезка и т.п.)';

-- ================================================
-- ЧАСТЬ 4: Создание таблицы актов производства
-- ================================================

CREATE TABLE IF NOT EXISTS production_acts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id UUID NOT NULL REFERENCES branches(id) ON DELETE CASCADE,
    output_item_id UUID NOT NULL REFERENCES nomenclature_items(id), -- Что произвели
    output_recipe_id UUID REFERENCES recipes(id), -- По какому рецепту
    output_quantity DECIMAL(15, 6) NOT NULL, -- Сколько произвели (в базовых единицах)
    output_unit VARCHAR(20) NOT NULL, -- Единица измерения
    
    -- Статус акта
    status VARCHAR(20) DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'CONFIRMED', 'CANCELLED')),
    
    -- Снимок рецепта на момент производства (заморожен)
    ingredient_snapshot JSONB, -- JSON с полным составом на момент производства
    
    -- Калькуляция себестоимости
    total_cost DECIMAL(12, 2) DEFAULT 0, -- Итоговая себестоимость партии
    cost_per_unit DECIMAL(12, 4) DEFAULT 0, -- Себестоимость единицы продукции
    
    -- Метаданные
    production_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    performed_by VARCHAR(255), -- Кто произвел
    notes TEXT, -- Примечания
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP
);

-- Индексы для актов производства
CREATE INDEX IF NOT EXISTS idx_production_acts_branch ON production_acts(branch_id);
CREATE INDEX IF NOT EXISTS idx_production_acts_output_item ON production_acts(output_item_id);
CREATE INDEX IF NOT EXISTS idx_production_acts_status ON production_acts(status);
CREATE INDEX IF NOT EXISTS idx_production_acts_date ON production_acts(production_date);

-- Комментарии
COMMENT ON TABLE production_acts IS 'Акты производства готовых изделий и полуфабрикатов';
COMMENT ON COLUMN production_acts.output_item_id IS 'UUID товара, который произвели';
COMMENT ON COLUMN production_acts.output_recipe_id IS 'UUID рецепта (может быть NULL для упрощенного производства)';
COMMENT ON COLUMN production_acts.ingredient_snapshot IS 'Замороженный снимок рецепта на момент производства (защита от изменений)';
COMMENT ON COLUMN production_acts.status IS 'Статус: DRAFT (черновик), CONFIRMED (подтвержден, списание выполнено), CANCELLED (отменен)';

-- ================================================
-- ЧАСТЬ 5: Создание trigger для автоматического расчета waste
-- ================================================

CREATE OR REPLACE FUNCTION calculate_waste_percentage()
RETURNS TRIGGER AS $$
BEGIN
    -- Автоматически вычисляем процент потерь если указаны брутто и нетто
    IF NEW.gross_quantity IS NOT NULL AND NEW.net_quantity IS NOT NULL AND NEW.gross_quantity > 0 THEN
        NEW.waste_percentage := ROUND(
            ((NEW.gross_quantity - NEW.net_quantity) / NEW.gross_quantity * 100)::numeric, 
            2
        );
    END IF;
    
    -- Автоматически вычисляем нетто если указаны брутто и процент потерь
    IF NEW.gross_quantity IS NOT NULL AND NEW.waste_percentage IS NOT NULL 
       AND (NEW.net_quantity IS NULL OR NEW.net_quantity = 0) THEN
        NEW.net_quantity := NEW.gross_quantity * (1 - NEW.waste_percentage / 100.0);
    END IF;
    
    -- Если указано только нетто, приравниваем брутто = нетто (без потерь)
    IF NEW.net_quantity IS NOT NULL AND (NEW.gross_quantity IS NULL OR NEW.gross_quantity = 0) THEN
        NEW.gross_quantity := NEW.net_quantity;
        NEW.waste_percentage := 0.00;
    END IF;
    
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Применяем trigger к recipe_ingredients
DROP TRIGGER IF EXISTS trigger_calculate_waste ON recipe_ingredients;
CREATE TRIGGER trigger_calculate_waste
    BEFORE INSERT OR UPDATE ON recipe_ingredients
    FOR EACH ROW
    EXECUTE FUNCTION calculate_waste_percentage();

-- ================================================
-- ЧАСТЬ 6: Обновление существующих данных
-- ================================================

-- Устанавливаем item_type для существующих товаров на основе флага is_saleable
UPDATE nomenclature_items 
SET item_type = 'FINISHED', has_recipe = TRUE
WHERE is_saleable = TRUE AND item_type IS NULL;

UPDATE nomenclature_items 
SET item_type = 'RAW', has_recipe = FALSE
WHERE is_saleable = FALSE AND item_type IS NULL;

-- Проставляем has_recipe для товаров, у которых есть рецепты
UPDATE nomenclature_items n
SET has_recipe = TRUE
WHERE EXISTS (
    SELECT 1 FROM recipes r 
    WHERE r.menu_item_id = n.id AND r.deleted_at IS NULL
);

-- Копируем quantity в net_quantity для существующих ингредиентов (если еще не скопировано)
UPDATE recipe_ingredients
SET net_quantity = COALESCE(net_quantity, quantity),
    gross_quantity = COALESCE(gross_quantity, quantity)
WHERE net_quantity IS NULL OR gross_quantity IS NULL;

-- ================================================
-- ЗАВЕРШЕНИЕ
-- ================================================

-- Проверка целостности данных
DO $$
DECLARE
    orphaned_count INTEGER;
BEGIN
    -- Проверяем, что у всех ингредиентов есть либо nomenclature_id, либо ingredient_recipe_id
    SELECT COUNT(*) INTO orphaned_count
    FROM recipe_ingredients
    WHERE nomenclature_id IS NULL AND ingredient_recipe_id IS NULL;
    
    IF orphaned_count > 0 THEN
        RAISE NOTICE 'ВНИМАНИЕ: Найдено % ингредиентов без привязки к номенклатуре или рецепту', orphaned_count;
    ELSE
        RAISE NOTICE 'Проверка целостности пройдена успешно';
    END IF;
END $$;

-- Логирование
DO $$
BEGIN
    RAISE NOTICE '✅ Миграция 032 применена успешно';
    RAISE NOTICE '  - Добавлена типизация товаров (RAW/SEMI_FINISHED/FINISHED)';
    RAISE NOTICE '  - Добавлена поддержка учета потерь (gross/net/waste%%)';
    RAISE NOTICE '  - Создана таблица production_acts для актов производства';
    RAISE NOTICE '  - Добавлены triggers для автоматического расчета потерь';
END $$;
