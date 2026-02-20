-- Уведомления для кухни (KDS): хранятся в БД, чтобы не терялись при выключенном приложении.
-- Доставка: Kafka (сохранность) + WebSocket (real-time). Consumer пишет сюда и шлёт в WS.
CREATE TABLE IF NOT EXISTS kitchen_notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    branch_id UUID NOT NULL,
    station_id UUID,
    type VARCHAR(50) NOT NULL, -- 'low_stock', 'expiry_risk', 'insufficient_ingredient', 'other'
    title VARCHAR(255) NOT NULL,
    message TEXT NOT NULL,
    payload JSONB DEFAULT '{}',   -- order_id, dish_name, ingredient_name, required_grams, available_grams, etc.
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_kitchen_notifications_branch_created 
 ON kitchen_notifications(branch_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_kitchen_notifications_unread 
 ON kitchen_notifications(branch_id, is_read) WHERE is_read = FALSE;
