-- Код доступа KDS для быстрого входа на планшете (отдельно от телефона/пароля)
ALTER TABLE staff ADD COLUMN IF NOT EXISTS kds_pin VARCHAR(20);
CREATE INDEX IF NOT EXISTS idx_staff_kds_pin ON staff(kds_pin) WHERE kds_pin IS NOT NULL AND kds_pin != '';
