-- Migration: Add variant_id to recipe_ingredients
-- Description: Добавляет поддержку ингредиентов для вариантов рецептов
--              Если variant_id IS NULL - это базовые ингредиенты рецепта
--              Если variant_id задан - это ингредиенты конкретного варианта (размер/тесто)

DO $$
BEGIN
    -- Добавляем колонку variant_id
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'recipe_ingredients' 
        AND column_name = 'variant_id'
    ) THEN
        ALTER TABLE recipe_ingredients 
        ADD COLUMN variant_id UUID;
        
        RAISE NOTICE 'Column variant_id added to recipe_ingredients';
    ELSE
        RAISE NOTICE 'Column variant_id already exists in recipe_ingredients';
    END IF;

    -- Создаем индекс для быстрого поиска ингредиентов варианта
    IF NOT EXISTS (
        SELECT 1 FROM pg_indexes 
        WHERE indexname = 'idx_recipe_ingredients_variant_id'
    ) THEN
        CREATE INDEX idx_recipe_ingredients_variant_id 
        ON recipe_ingredients(variant_id);
        
        RAISE NOTICE 'Index idx_recipe_ingredients_variant_id created';
    ELSE
        RAISE NOTICE 'Index idx_recipe_ingredients_variant_id already exists';
    END IF;

    -- Добавляем внешний ключ на product_variants (если таблица существует)
    IF EXISTS (
        SELECT 1 FROM information_schema.tables 
        WHERE table_name = 'product_variants'
    ) THEN
        -- Удаляем старый FK если есть
        IF EXISTS (
            SELECT 1 FROM information_schema.table_constraints 
            WHERE constraint_name = 'fk_recipe_ingredients_variant'
            AND table_name = 'recipe_ingredients'
        ) THEN
            ALTER TABLE recipe_ingredients 
            DROP CONSTRAINT fk_recipe_ingredients_variant;
        END IF;

        -- Создаем новый FK
        ALTER TABLE recipe_ingredients 
        ADD CONSTRAINT fk_recipe_ingredients_variant 
        FOREIGN KEY (variant_id) 
        REFERENCES product_variants(id) 
        ON DELETE CASCADE;
        
        RAISE NOTICE 'Foreign key fk_recipe_ingredients_variant added';
    ELSE
        RAISE NOTICE 'Table product_variants does not exist, skipping FK creation';
    END IF;

    -- Добавляем комментарий
    COMMENT ON COLUMN recipe_ingredients.variant_id IS 
    'ID варианта рецепта (размер/тесто). NULL = базовые ингредиенты рецепта, UUID = ингредиенты конкретного варианта';

    RAISE NOTICE 'Migration 040 completed successfully';
END $$;


