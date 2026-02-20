# Inventory System – Quick Start Guide

## 🚀 Быстрый старт

### 1. Запустить миграцию

```bash
# Миграция выполнится автоматически при запуске сервера
# Или вручную:
psql $DATABASE_URL -f migrations/030_inventory_uom_wac.sql
```

### 2. Создать UOM конвертацию для товара

```bash
curl -X POST http://localhost:8080/api/v1/inventory/uom-conversions \
  -H "Content-Type: application/json" \
  -d '{
    "nomenclature_id": "YOUR-PRODUCT-UUID",
    "purchase_unit": "Case 12×1L",
    "base_unit": "ml",
    "multiplier": 12000,
    "is_default": true
  }'
```

### 3. Оприходовать товар (Goods Receipt)

```bash
curl -X POST http://localhost:8080/api/v1/inventory/goods-receipt \
  -H "Content-Type: application/json" \
  -d '{
    "branch_id": "YOUR-BRANCH-UUID",
    "invoice_number": "INV-2024-001",
    "performed_by": "admin",
    "lines": [
      {
        "nomenclature_id": "YOUR-PRODUCT-UUID",
        "purchase_qty": 10,
        "purchase_unit": "kg",
        "unit_price": 230
      }
    ]
  }'
```

### 4. Проверить остатки

```bash
# Из Postgres (точные данные)
curl http://localhost:8080/api/v1/inventory/ledger?branch_id=YOUR-BRANCH-UUID

# Из Redis (быстрый кеш)
curl "http://localhost:8080/api/v1/inventory/cached-stock?branch_id=YOUR-BRANCH-UUID&nomenclature_id=YOUR-PRODUCT-UUID"
```

### 5. Списать при продаже (KDS)

```bash
curl -X POST http://localhost:8080/api/v1/inventory/kds-depletion \
  -H "Content-Type: application/json" \
  -d '{
    "recipe_id": "YOUR-RECIPE-UUID",
    "quantity": 1,
    "branch_id": "YOUR-BRANCH-UUID",
    "order_id": "YOUR-ORDER-UUID"
  }'
```

---

## 📋 Основные endpoints

| Method | Endpoint | Описание |
|--------|----------|----------|
| POST | `/inventory/goods-receipt` | Оприходование товара (накладная) |
| POST | `/inventory/kds-depletion` | Списание при продаже (KDS) |
| POST | `/inventory/check-stock` | Проверка доступности перед заказом |
| GET | `/inventory/ledger` | Просмотр остатков (WAC) |
| GET | `/inventory/log` | Журнал транзакций (audit) |
| POST | `/inventory/adjust` | Ручная корректировка |
| GET/POST/PUT/DELETE | `/inventory/uom-conversions` | CRUD UOM конвертаций |
| GET | `/inventory/cached-stock` | Instant stock из Redis |
| POST | `/inventory/rebuild` | Пересчитать из stock_batches |

---

## 🔧 Настройка

### Environment Variables

```bash
# Redis (опционально, но рекомендуется для production)
REDIS_URL=redis://localhost:6379
# или для Redis Sentinel:
REDIS_SENTINEL_ADDRS=sentinel1:26379,sentinel2:26379,sentinel3:26379
REDIS_MASTER_NAME=mymaster

# PostgreSQL (обязательно)
DATABASE_URL=postgresql://user:password@localhost:5432/erp_db
```

### Go Code

```go
// main.go уже обновлен, сервис инициализируется автоматически:

inventoryService := services.NewInventoryService(db, redisUtil)
inventoryController := api.NewInventoryController(inventoryService)

// Routes registered at /api/v1/inventory/*
```

---

## 📊 Мониторинг

### Проверка WAC для товара

```sql
SELECT nomenclature_id, branch_id,
       quantity_on_hand,
       weighted_avg_cost,
       total_cost_value,
       last_receipt_date
FROM product_inventory
WHERE nomenclature_id = 'YOUR-PRODUCT-UUID';
```

### Аудит транзакций за день

```sql
SELECT transaction_type, COUNT(*), SUM(ABS(incoming_qty + outgoing_qty))
FROM inventory_log
WHERE created_at >= CURRENT_DATE
GROUP BY transaction_type
ORDER BY COUNT(*) DESC;
```

### Top-10 дорогих товаров по WAC

```sql
SELECT n.name, pi.weighted_avg_cost, pi.quantity_on_hand,
       pi.total_cost_value
FROM product_inventory pi
JOIN nomenclature_items n ON n.id = pi.nomenclature_id
ORDER BY pi.weighted_avg_cost DESC
LIMIT 10;
```

---

## ⚠️ Troubleshooting

### Ошибка: "insufficient stock"

**Причина:** Недостаточно остатков на складе.

**Решение:**
1. Проверить остатки: `GET /inventory/ledger`
2. Оприходовать товар: `POST /inventory/goods-receipt`
3. Или скорректировать: `POST /inventory/adjust`

---

### Ошибка: "UOM conversion not found"

**Причина:** Не настроена конвертация для `purchase_unit`.

**Решение:**
```bash
curl -X POST http://localhost:8080/api/v1/inventory/uom-conversions \
  -d '{
    "nomenclature_id": "...",
    "purchase_unit": "YOUR-UNIT",
    "base_unit": "g",
    "multiplier": 1000,
    "is_default": true
  }'
```

---

### Redis недоступен

**Симптом:** Логи показывают `⚠️ Redis connection failed`.

**Решение:**
- Система продолжит работать с fallback на Postgres
- Для production рекомендуется настроить Redis для производительности
- Проверить `REDIS_URL` в environment variables

---

## 📈 Performance Tips

### 1. Используйте Redis для instant stock checks

```go
// Вместо:
GET /inventory/ledger  // ~50ms

// Используйте:
GET /inventory/cached-stock  // ~2ms
```

### 2. Batch operations для массового оприходования

```json
{
  "lines": [
    {"nomenclature_id": "...", "purchase_qty": 10, ...},
    {"nomenclature_id": "...", "purchase_qty": 20, ...},
    {"nomenclature_id": "...", "purchase_qty": 15, ...}
    // до 1000 строк в одной транзакции
  ]
}
```

### 3. Partitioning для больших объемов

Если `inventory_log` > 10M строк, рекомендуется партиционирование по месяцам:

```sql
-- Создать партиции по месяцам
CREATE TABLE inventory_log_2024_01 PARTITION OF inventory_log
    FOR VALUES FROM ('2024-01-01') TO ('2024-02-01');
```

---

## 🎓 Best Practices

### 1. Всегда указывайте `purchase_unit`

```json
// ✅ Хорошо
{"purchase_qty": 10, "purchase_unit": "kg", "unit_price": 230}

// ⚠️ Допустимо (использует default conversion)
{"purchase_qty": 10, "unit_price": 230}
```

### 2. Создавайте UOM conversions для всех упаковок

```json
// Товар: Olive Oil
// Создать конвертации для всех типов упаковок:
{"purchase_unit": "Bottle 1L", "multiplier": 1000}
{"purchase_unit": "Case 12×1L", "multiplier": 12000}
{"purchase_unit": "Barrel 200L", "multiplier": 200000}
```

### 3. Регулярно проверяйте inventory_log

```sql
-- Ежедневная сверка: opening + incoming - outgoing = closing
SELECT *
FROM inventory_log
WHERE closing_balance != opening_balance + incoming_qty - outgoing_qty;
-- Должно вернуть 0 строк
```

---

## 🔗 Полная документация

См. [INVENTORY_UOM_ARCHITECTURE.md](./INVENTORY_UOM_ARCHITECTURE.md) для:
- Детальное описание архитектуры
- ER-диаграмма
- Примеры расчета WAC
- Защита от race conditions
- И многое другое

---

**Готово! 🎉 Теперь у вас профессиональная система управления складом.**

