-- Migration: Add city and coordinates to branches
-- Description: Добавляет поля для города и координат (широта/долгота) в таблицу branches
--              Это необходимо для отображения филиалов на карте и фильтрации по городу

DO $$
BEGIN
    -- Добавляем колонку city (город)
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'branches' 
        AND column_name = 'city'
    ) THEN
        ALTER TABLE branches 
        ADD COLUMN city VARCHAR(100);
        
        RAISE NOTICE 'Column city added to branches';
    ELSE
        RAISE NOTICE 'Column city already exists in branches';
    END IF;

    -- Добавляем колонку latitude (широта)
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'branches' 
        AND column_name = 'latitude'
    ) THEN
        ALTER TABLE branches 
        ADD COLUMN latitude DECIMAL(10,8);
        
        RAISE NOTICE 'Column latitude added to branches';
    ELSE
        RAISE NOTICE 'Column latitude already exists in branches';
    END IF;

    -- Добавляем колонку longitude (долгота)
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns 
        WHERE table_name = 'branches' 
        AND column_name = 'longitude'
    ) THEN
        ALTER TABLE branches 
        ADD COLUMN longitude DECIMAL(11,8);
        
        RAISE NOTICE 'Column longitude added to branches';
    ELSE
        RAISE NOTICE 'Column longitude already exists in branches';
    END IF;

    -- Создаем индекс для быстрого поиска филиалов по городу
    IF NOT EXISTS (
        SELECT 1 FROM pg_indexes 
        WHERE indexname = 'idx_branches_city'
    ) THEN
        CREATE INDEX idx_branches_city 
        ON branches(city);
        
        RAISE NOTICE 'Index idx_branches_city created';
    ELSE
        RAISE NOTICE 'Index idx_branches_city already exists';
    END IF;

    -- Создаем составной индекс для поиска по координатам (для геопоиска)
    IF NOT EXISTS (
        SELECT 1 FROM pg_indexes 
        WHERE indexname = 'idx_branches_coordinates'
    ) THEN
        CREATE INDEX idx_branches_coordinates 
        ON branches(latitude, longitude) 
        WHERE latitude IS NOT NULL AND longitude IS NOT NULL;
        
        RAISE NOTICE 'Index idx_branches_coordinates created';
    ELSE
        RAISE NOTICE 'Index idx_branches_coordinates already exists';
    END IF;

    -- Добавляем комментарии к колонкам
    COMMENT ON COLUMN branches.city IS 'Город, где находится филиал';
    COMMENT ON COLUMN branches.latitude IS 'Широта филиала (координаты на карте)';
    COMMENT ON COLUMN branches.longitude IS 'Долгота филиала (координаты на карте)';

    RAISE NOTICE 'Migration 041 completed successfully';
END $$;

