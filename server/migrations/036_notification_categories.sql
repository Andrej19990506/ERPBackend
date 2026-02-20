-- Категории уведомлений: склад, технолог, HR, управление производством (гибрид: общая вкладка + фильтр по категории).
ALTER TABLE kitchen_notifications
ADD COLUMN IF NOT EXISTS category_code VARCHAR(50) NOT NULL DEFAULT 'technologist';

COMMENT ON COLUMN kitchen_notifications.category_code IS 'warehouse, technologist, hr, production_management';

CREATE INDEX IF NOT EXISTS idx_kitchen_notifications_category
ON kitchen_notifications(branch_id, category_code, created_at DESC);



