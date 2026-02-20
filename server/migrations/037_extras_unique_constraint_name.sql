-- Приводим имя UNIQUE-ограничения на extras(name) к тому, что ожидает GORM (uni_extras_name).
-- Иначе AutoMigrate падает: constraint "uni_extras_name" of relation "extras" does not exist
-- (в 001_init_menu.sql создано UNIQUE без имени → PostgreSQL даёт extras_name_key).

DO $$
DECLARE
  con_name text;
BEGIN
  -- Найти текущее UNIQUE-ограничение по колонке name в extras
  SELECT c.conname INTO con_name
  FROM pg_constraint c
  JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey) AND a.attnum > 0 AND NOT a.attisdropped
  WHERE c.conrelid = 'extras'::regclass
    AND c.contype = 'u'
    AND a.attname = 'name'
  LIMIT 1;

  IF con_name IS NOT NULL AND con_name != 'uni_extras_name' THEN
    EXECUTE format('ALTER TABLE extras DROP CONSTRAINT %I', con_name);
    RAISE NOTICE 'Dropped constraint % on extras(name)', con_name;
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'extras'::regclass AND conname = 'uni_extras_name') THEN
    ALTER TABLE extras ADD CONSTRAINT uni_extras_name UNIQUE (name);
    RAISE NOTICE 'Added constraint uni_extras_name on extras(name)';
  END IF;
END $$;
