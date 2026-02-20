-- Миграция: Добавление полей timezone, schedule, экстренного закрытия и плановых выходных

-- Добавляем timezone в legal_entities
ALTER TABLE legal_entities 
ADD COLUMN IF NOT EXISTS timezone VARCHAR(50) DEFAULT 'Asia/Krasnoyarsk';

-- Добавляем timezone и schedule в branches
ALTER TABLE branches 
ADD COLUMN IF NOT EXISTS timezone VARCHAR(50) DEFAULT 'Asia/Krasnoyarsk',
ADD COLUMN IF NOT EXISTS schedule JSONB;

-- Добавляем поля для экстренного закрытия
ALTER TABLE branches
ADD COLUMN IF NOT EXISTS is_temporary_closed BOOLEAN NOT NULL DEFAULT false,
ADD COLUMN IF NOT EXISTS temporary_closed_until TIMESTAMPTZ,
ADD COLUMN IF NOT EXISTS temporary_closed_reason VARCHAR(255);

-- Добавляем поле для плановых выходных/праздников
ALTER TABLE branches
ADD COLUMN IF NOT EXISTS closed_dates JSONB DEFAULT '[]';

-- Добавляем версионирование для кэша
ALTER TABLE branches
ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1;

ALTER TABLE legal_entities
ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1;

-- Добавляем поля аудита
ALTER TABLE branches
ADD COLUMN IF NOT EXISTS created_by VARCHAR(255),
ADD COLUMN IF NOT EXISTS updated_by VARCHAR(255);

ALTER TABLE legal_entities
ADD COLUMN IF NOT EXISTS created_by VARCHAR(255),
ADD COLUMN IF NOT EXISTS updated_by VARCHAR(255);

-- Добавляем поле manager_name для филиалов
ALTER TABLE branches
ADD COLUMN IF NOT EXISTS manager_name VARCHAR(255);

-- Добавляем тип филиала и платежные методы
ALTER TABLE branches
ADD COLUMN IF NOT EXISTS branch_type VARCHAR(50) DEFAULT 'dine_in',
ADD COLUMN IF NOT EXISTS accepted_payments JSONB DEFAULT '[]';

-- Комментарии к новым полям
COMMENT ON COLUMN branches.branch_type IS 'Тип филиала: "dine_in" (с залом - доставка, самовывоз, в зале), "delivery_only" (только доставка), "dark_kitchen" (только доставка, без приема гостей), "pickup_only" (только самовывоз, без доставки и без зала)';
COMMENT ON COLUMN branches.accepted_payments IS 'Платежные методы (JSONB массив): ["cash", "card", "online"]';

-- Комментарии к полям
COMMENT ON COLUMN legal_entities.timezone IS 'Часовой пояс ИП (IANA timezone, например Asia/Krasnoyarsk)';
COMMENT ON COLUMN branches.timezone IS 'Часовой пояс филиала (IANA timezone, например Asia/Krasnoyarsk)';
COMMENT ON COLUMN branches.schedule IS 'Расписание работы филиала (JSONB массив с расписанием на каждый день)';
COMMENT ON COLUMN branches.is_temporary_closed IS 'Временно закрыт (экстренное закрытие)';
COMMENT ON COLUMN branches.temporary_closed_until IS 'Закрыт до указанной даты (NULL = до ручного открытия)';
COMMENT ON COLUMN branches.temporary_closed_reason IS 'Причина закрытия: "авария", "санитарный день" и т.д.';
COMMENT ON COLUMN branches.closed_dates IS 'Плановые выходные/праздники (JSONB массив дат: ["2024-01-01", "2024-01-07"])';
COMMENT ON COLUMN branches.version IS 'Версия для инвалидации кэша (инкрементируется при каждом обновлении)';
COMMENT ON COLUMN legal_entities.version IS 'Версия для инвалидации кэша (инкрементируется при каждом обновлении)';
COMMENT ON COLUMN branches.created_by IS 'Кто создал филиал (user_id из auth-service)';
COMMENT ON COLUMN branches.updated_by IS 'Кто обновил филиал (user_id из auth-service)';
COMMENT ON COLUMN legal_entities.created_by IS 'Кто создал ИП (user_id из auth-service)';
COMMENT ON COLUMN legal_entities.updated_by IS 'Кто обновил ИП (user_id из auth-service)';
COMMENT ON COLUMN branches.manager_name IS 'Кто отвечает за филиал (ФИО менеджера)';

-- Добавляем финансовые реквизиты в legal_entities (для finance-service)
ALTER TABLE legal_entities
ADD COLUMN IF NOT EXISTS bank_account VARCHAR(255),
ADD COLUMN IF NOT EXISTS bic VARCHAR(9),
ADD COLUMN IF NOT EXISTS tax_system VARCHAR(50),
ADD COLUMN IF NOT EXISTS cash_register_id VARCHAR(255);

-- Комментарии к финансовым реквизитам
COMMENT ON COLUMN legal_entities.bank_account IS 'Банковский счет (для finance-service)';
COMMENT ON COLUMN legal_entities.bic IS 'БИК банка (9 цифр)';
COMMENT ON COLUMN legal_entities.tax_system IS 'Система налогообложения (УСН, ОСН, ЕНВД и т.д.)';
COMMENT ON COLUMN legal_entities.cash_register_id IS 'ID кассового аппарата (для онлайн-касс)';

-- Пример структуры schedule:
-- [
--   {"day": "mon", "is_24h": true, "is_open": true},
--   {"day": "tue", "is_24h": false, "open": "09:00", "close": "22:00", "is_open": true},
--   {"day": "wed", "is_24h": false, "open": "09:00", "close": "22:00", "is_open": true, "breaks": [{"start_time": "14:00", "end_time": "15:00"}]},
--   {"day": "thu", "is_24h": false, "open": "09:00", "close": "22:00", "is_open": true},
--   {"day": "fri", "is_24h": false, "open": "09:00", "close": "22:00", "is_open": true},
--   {"day": "sat", "is_24h": false, "open": "10:00", "close": "20:00", "is_open": true},
--   {"day": "sun", "is_open": false}
-- ]

