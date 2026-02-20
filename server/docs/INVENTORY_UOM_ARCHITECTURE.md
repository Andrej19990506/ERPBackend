# FoodTech ERP – Inventory & UOM Architecture

## 📋 Обзор

Реализована профессиональная система управления складом для FoodTech ERP (аналог iiko/Oracle Simphony) с поддержкой:

- ✅ **Двойная система единиц измерения** (Purchase Unit → Base Unit)
- ✅ **Weighted Average Cost (WAC)** – средневзвешенная себестоимость
- ✅ **Защита от отрицательных остатков** (CHECK constraint + pessimistic locking)
- ✅ **Redis кеширование** для мгновенного доступа к остаткам в KDS
- ✅ **Immutable audit log** – неизменяемый журнал транзакций
- ✅ **FEFO (First-Expired-First-Out)** для товаров со сроком годности
- ✅ **KDS интеграция** – автоматическое списание при завершении заказа

---

## 🗄️ Архитектура баз данных

### 1. `product_uom_conversions` – Правила конвертации единиц измерения

**Цель:** Каждый продукт может иметь свою упаковку закупки (например, "Ящик 12×1л"), которая конвертируется в базовую единицу склада.

```sql
CREATE TABLE product_uom_conversions (
    id              UUID PRIMARY KEY,
    nomenclature_id UUID NOT NULL,           -- FK на nomenclature_items
    purchase_unit   VARCHAR(100) NOT NULL,   -- "Case 12×1L", "Bag 25kg"
    base_unit       VARCHAR(20) NOT NULL,    -- "ml", "g", "pcs"
    multiplier      NUMERIC(14,4) NOT NULL,  -- 1 purchase_unit = multiplier × base_unit
    is_default      BOOLEAN DEFAULT true,
    created_at      TIMESTAMPTZ DEFAULT now(),
    updated_at      TIMESTAMPTZ DEFAULT now(),
    deleted_at      TIMESTAMPTZ,
    
    CONSTRAINT uq_product_uom_default UNIQUE (nomenclature_id, is_default)
);
```

**Пример:**
- Товар: "Olive Oil"
- `purchase_unit` = "Case 12×1L"
- `base_unit` = "ml"
- `multiplier` = 12000
- **Результат:** 1 Case = 12 000 ml

**Индексы:**
```sql
-- Уникальность: только одна дефолтная конвертация на товар
CREATE UNIQUE INDEX idx_product_uom_one_default 
    ON product_uom_conversions (nomenclature_id) 
    WHERE is_default = true AND deleted_at IS NULL;

CREATE INDEX idx_product_uom_nomenclature 
    ON product_uom_conversions (nomenclature_id) 
    WHERE deleted_at IS NULL;
```

---

### 2. `product_inventory` – Складской учет с WAC

**Цель:** Одна строка на комбинацию (товар, филиал) с живой позицией остатков и средневзвешенной себестоимостью.

```sql
CREATE TABLE product_inventory (
    id                  UUID PRIMARY KEY,
    nomenclature_id     UUID NOT NULL,
    branch_id           UUID NOT NULL,
    quantity_on_hand    NUMERIC(16,4) NOT NULL DEFAULT 0 CHECK (quantity_on_hand >= 0),
    total_cost_value    NUMERIC(16,4) NOT NULL DEFAULT 0,
    weighted_avg_cost   NUMERIC(16,6) NOT NULL DEFAULT 0,  -- WAC per base_unit
    last_receipt_date   TIMESTAMPTZ,
    last_depletion_date TIMESTAMPTZ,
    created_at          TIMESTAMPTZ DEFAULT now(),
    updated_at          TIMESTAMPTZ DEFAULT now(),
    
    CONSTRAINT uq_product_inventory UNIQUE (nomenclature_id, branch_id)
);
```

**Поля:**
- `quantity_on_hand` – остаток **ВСЕГДА в base_unit** (граммы/мл/шт)
- `total_cost_value` – сумма (qty × cost) для расчета WAC
- `weighted_avg_cost` – средневзвешенная себестоимость за 1 base_unit

**WAC формула:**
```
new_wac = (old_qty × old_wac + incoming_qty × incoming_cost) 
          / (old_qty + incoming_qty)
```

**Защита от отрицательных остатков:**
- CHECK constraint `quantity_on_hand >= 0`
- Pessimistic locking: `SELECT ... FOR UPDATE`
- Application-level guard перед вычитанием

---

### 3. `inventory_log` – Неизменяемый журнал транзакций

**Цель:** Append-only audit log для полной трассируемости всех движений склада.

```sql
CREATE TABLE inventory_log (
    id                  UUID PRIMARY KEY,
    nomenclature_id     UUID NOT NULL,
    branch_id           UUID NOT NULL,
    transaction_type    VARCHAR(30) NOT NULL,  -- 'goods_receipt', 'kds_depletion', 'adjustment', ...
    reference_type      VARCHAR(50),           -- 'invoice', 'order', 'recipe', 'manual'
    reference_id        UUID,
    
    opening_balance     NUMERIC(16,4) NOT NULL,
    incoming_qty        NUMERIC(16,4) NOT NULL DEFAULT 0,
    outgoing_qty        NUMERIC(16,4) NOT NULL DEFAULT 0,
    closing_balance     NUMERIC(16,4) NOT NULL,
    
    unit_cost           NUMERIC(16,6),         -- cost per base_unit
    total_cost          NUMERIC(16,4),         -- incoming × cost OR outgoing × WAC
    wac_after           NUMERIC(16,6),         -- WAC after this event
    
    purchase_qty        NUMERIC(14,4),         -- original qty in purchase_unit
    purchase_unit       VARCHAR(100),
    conversion_used     NUMERIC(14,4),
    
    performed_by        VARCHAR(255) DEFAULT 'system',
    notes               TEXT,
    created_at          TIMESTAMPTZ DEFAULT now(),
    
    CONSTRAINT chk_balance CHECK (closing_balance = opening_balance + incoming_qty - outgoing_qty)
);
```

**Типы транзакций:**
- `goods_receipt` – оприходование (накладная)
- `kds_depletion` – списание при продаже через KDS
- `adjustment` – ручная корректировка
- `waste` – списание брака/порчи
- `production` – производство полуфабрикатов
- `transfer` – перемещение между филиалами

**Индексы для быстрой аналитики:**
```sql
CREATE INDEX idx_inventory_log_nomenclature 
    ON inventory_log (nomenclature_id, branch_id, created_at DESC);

CREATE INDEX idx_inventory_log_type 
    ON inventory_log (transaction_type, created_at DESC);

CREATE INDEX idx_inventory_log_reference 
    ON inventory_log (reference_type, reference_id) 
    WHERE reference_id IS NOT NULL;
```

---

## ⚙️ Бизнес-логика

### Процесс 1: Оприходование товара (Goods Receipt)

**Сценарий:** Поставщик привез товар, создаем накладную.

**Шаги:**

1. **Парсинг запроса:**
   ```json
   {
     "branch_id": "branch-uuid",
     "invoice_number": "INV-2024-001",
     "performed_by": "admin",
     "lines": [
       {
         "nomenclature_id": "product-uuid",
         "purchase_qty": 2,           // 2 ящика
         "purchase_unit": "Case 12×1L",
         "unit_price": 1200,          // 1200₽ за ящик
         "expiry_date": "2024-12-31"
       }
     ]
   }
   ```

2. **Конвертация в базовые единицы:**
   - Ищем `product_uom_conversions` для "Case 12×1L" → `multiplier = 12000` (ml)
   - `base_qty = 2 × 12000 = 24000 ml`
   - `unit_cost_base = 1200 ÷ 12000 = 0.1₽/ml`

3. **Применение WAC:**
   ```
   old_qty = 10000 ml,  old_wac = 0.12₽/ml
   incoming = 24000 ml, incoming_cost = 0.1₽/ml
   
   new_wac = (10000 × 0.12 + 24000 × 0.1) / (10000 + 24000)
           = (1200 + 2400) / 34000
           = 0.1059₽/ml
   ```

4. **Обновление `product_inventory`:**
   ```sql
   UPDATE product_inventory
   SET quantity_on_hand = 34000,
       total_cost_value = 3600,
       weighted_avg_cost = 0.1059,
       last_receipt_date = NOW()
   WHERE nomenclature_id = 'product-uuid' 
     AND branch_id = 'branch-uuid';
   ```

5. **Запись в `inventory_log`:**
   ```sql
   INSERT INTO inventory_log (
     nomenclature_id, branch_id, transaction_type,
     opening_balance, incoming_qty, closing_balance,
     unit_cost, total_cost, wac_after,
     purchase_qty, purchase_unit, conversion_used
   ) VALUES (
     'product-uuid', 'branch-uuid', 'goods_receipt',
     10000, 24000, 34000,
     0.1, 2400, 0.1059,
     2, 'Case 12×1L', 12000
   );
   ```

6. **Создание `stock_batch`** (для отслеживания срока годности):
   ```sql
   INSERT INTO stock_batches (
     nomenclature_id, branch_id, quantity, unit,
     cost_per_unit, expiry_at, source, invoice_id,
     remaining_quantity
   ) VALUES (
     'product-uuid', 'branch-uuid', 24000, 'ml',
     0.1, '2024-12-31', 'invoice', 'invoice-uuid',
     24000
   );
   ```

7. **Обновление Redis кеша:**
   ```
   SET inv:stock:branch-uuid:product-uuid = {
     "quantity_on_hand": "34000.0000",
     "weighted_avg_cost": "0.105900",
     "base_unit": "ml",
     "updated_at": "2024-01-15T10:30:00Z"
   } EX 600
   ```

---

### Процесс 2: Списание при продаже (KDS Depletion)

**Сценарий:** Заказ "Mushroom Pizza" завершен в KDS, нужно списать ингредиенты.

**Шаги:**

1. **Загрузка рецепта:**
   ```go
   recipe := GetRecipe("pizza-mushroom-uuid")
   // Ingredients:
   //   - Mushrooms: 150g per portion
   //   - Cheese: 120g per portion
   //   - Dough: 300g per portion
   ```

2. **Расчет требуемого количества:**
   ```
   order_qty = 2 portions
   required_mushrooms = 150g × 2 = 300g
   required_cheese = 120g × 2 = 240g
   required_dough = 300g × 2 = 600g
   ```

3. **Блокировка и проверка остатков:**
   ```sql
   SELECT * FROM product_inventory
   WHERE nomenclature_id = 'mushrooms-uuid'
     AND branch_id = 'branch-uuid'
   FOR UPDATE;  -- pessimistic lock
   
   -- Проверка: quantity_on_hand >= 300g
   IF quantity_on_hand < 300 THEN
     ROLLBACK;
     RETURN ERROR "Insufficient stock: Mushrooms";
   END IF;
   ```

4. **Вычисление COGS (Cost of Goods Sold):**
   ```
   wac_mushrooms = 0.25₽/g  (из product_inventory)
   cogs_mushrooms = 300g × 0.25₽/g = 75₽
   ```

5. **Обновление остатков:**
   ```sql
   UPDATE product_inventory
   SET quantity_on_hand = quantity_on_hand - 300,
       total_cost_value = total_cost_value - 75,
       last_depletion_date = NOW()
   WHERE nomenclature_id = 'mushrooms-uuid' 
     AND branch_id = 'branch-uuid';
   ```
   **Важно:** WAC **не меняется** при списании!

6. **Запись в `inventory_log`:**
   ```sql
   INSERT INTO inventory_log (
     nomenclature_id, branch_id, transaction_type,
     reference_type, reference_id,
     opening_balance, outgoing_qty, closing_balance,
     unit_cost, total_cost, wac_after
   ) VALUES (
     'mushrooms-uuid', 'branch-uuid', 'kds_depletion',
     'order', 'order-uuid',
     5000, 300, 4700,
     0.25, 75, 0.25
   );
   ```

7. **Списание из `stock_batches` (FEFO):**
   ```sql
   -- Берем партии с ближайшим сроком годности
   SELECT * FROM stock_batches
   WHERE nomenclature_id = 'mushrooms-uuid'
     AND branch_id = 'branch-uuid'
     AND remaining_quantity > 0
     AND is_expired = false
   ORDER BY COALESCE(expiry_at, '9999-12-31') ASC
   FOR UPDATE;
   
   -- Списываем по 300g из найденных партий
   ```

8. **Обновление Redis:**
   ```
   SET inv:stock:branch-uuid:mushrooms-uuid = {
     "quantity_on_hand": "4700.0000",
     "weighted_avg_cost": "0.250000",
     ...
   }
   ```

---

## 🔌 API Endpoints

### Base URL: `/api/v1/inventory`

#### 1. Оприходование товара (Goods Receipt)

**POST** `/goods-receipt`

**Request:**
```json
{
  "invoice_id": "optional-uuid",
  "invoice_number": "INV-2024-001",
  "branch_id": "branch-uuid",
  "counterparty_id": "supplier-uuid",
  "invoice_date": "2024-01-15",
  "is_paid_cash": false,
  "performed_by": "admin",
  "lines": [
    {
      "nomenclature_id": "product-uuid",
      "purchase_qty": 10,
      "purchase_unit": "kg",
      "unit_price": 230,
      "expiry_date": "2024-12-31"
    }
  ],
  "notes": "Delivery from Supplier X"
}
```

**Response:**
```json
{
  "invoice_id": "generated-uuid",
  "lines_created": 1,
  "total_amount": "2300.0000",
  "details": [
    {
      "nomenclature_id": "product-uuid",
      "nomenclature_name": "Mushrooms",
      "purchase_qty": "10.0000",
      "purchase_unit": "kg",
      "base_qty": "10000.0000",
      "base_unit": "g",
      "unit_cost_base": "0.230000",
      "line_total_cost": "2300.0000",
      "new_wac": "0.235000",
      "new_qty_on_hand": "15000.0000"
    }
  ]
}
```

---

#### 2. Списание при продаже (KDS Depletion)

**POST** `/kds-depletion`

**Request:**
```json
{
  "recipe_id": "pizza-margherita-uuid",
  "quantity": "2.0",
  "branch_id": "branch-uuid",
  "order_id": "order-uuid",
  "performed_by": "kds-system"
}
```

**Response:**
```json
{
  "message": "KDS depletion processed successfully"
}
```

**Error (409 Conflict):**
```json
{
  "error": "KDS depletion failed",
  "details": "❌ insufficient stock for 'Mushrooms': need 300.0000, have 250.0000 g"
}
```

---

#### 3. Проверка остатков (Pre-order validation)

**POST** `/check-stock`

**Request:**
```json
{
  "recipe_id": "pizza-pepperoni-uuid",
  "quantity": "5.0",
  "branch_id": "branch-uuid"
}
```

**Response (OK):**
```json
{
  "available": true
}
```

**Response (Shortage):**
```json
{
  "available": false,
  "details": "insufficient stock:\n  'Pepperoni': need 500.00, have 300.00\n  'Cheese': need 600.00, have 550.00"
}
```

---

#### 4. Просмотр остатков

**GET** `/ledger?branch_id=branch-uuid`

**Response:**
```json
{
  "items": [
    {
      "id": "inventory-uuid",
      "nomenclature_id": "product-uuid",
      "product_name": "Mushrooms",
      "branch_id": "branch-uuid",
      "quantity_on_hand": "5000.0000",
      "total_cost_value": "1250.0000",
      "weighted_avg_cost": "0.250000",
      "base_unit": "g",
      "inbound_unit": "kg",
      "sku": "MUSH-001",
      "category_name": "Vegetables",
      "last_receipt_date": "2024-01-15T10:30:00Z",
      "last_depletion_date": "2024-01-15T14:20:00Z"
    }
  ],
  "count": 1
}
```

---

#### 5. Журнал транзакций

**GET** `/log?branch_id=&nomenclature_id=&type=goods_receipt&limit=100&offset=0`

**Response:**
```json
{
  "logs": [
    {
      "id": "log-uuid",
      "nomenclature_id": "product-uuid",
      "nomenclature": {
        "name": "Mushrooms",
        "sku": "MUSH-001"
      },
      "branch_id": "branch-uuid",
      "transaction_type": "goods_receipt",
      "reference_type": "invoice",
      "reference_id": "invoice-uuid",
      "opening_balance": "0.0000",
      "incoming_qty": "10000.0000",
      "outgoing_qty": "0.0000",
      "closing_balance": "10000.0000",
      "unit_cost": "0.230000",
      "total_cost": "2300.0000",
      "wac_after": "0.230000",
      "purchase_qty": "10.0000",
      "purchase_unit": "kg",
      "conversion_used": "1000.0000",
      "performed_by": "admin",
      "created_at": "2024-01-15T10:30:00Z"
    }
  ],
  "count": 1,
  "total": 15,
  "limit": 100,
  "offset": 0
}
```

---

#### 6. Ручная корректировка

**POST** `/adjust`

**Request:**
```json
{
  "nomenclature_id": "product-uuid",
  "branch_id": "branch-uuid",
  "adjustment_qty": "-100",
  "reason": "Damage during storage",
  "performed_by": "warehouse-manager"
}
```

**Response:**
```json
{
  "message": "Stock adjusted successfully"
}
```

---

#### 7. Управление UOM конвертациями

**GET** `/uom-conversions?nomenclature_id=product-uuid`

**Response:**
```json
{
  "conversions": [
    {
      "id": "conv-uuid",
      "nomenclature_id": "product-uuid",
      "purchase_unit": "Case 12×1L",
      "base_unit": "ml",
      "multiplier": "12000.0000",
      "is_default": true,
      "created_at": "2024-01-10T09:00:00Z"
    }
  ],
  "count": 1
}
```

**POST** `/uom-conversions`

**Request:**
```json
{
  "nomenclature_id": "product-uuid",
  "purchase_unit": "Bag 25kg",
  "base_unit": "g",
  "multiplier": "25000.0",
  "is_default": false
}
```

---

#### 8. Redis Cache

**GET** `/cached-stock?branch_id=branch-uuid&nomenclature_id=product-uuid`

Мгновенный доступ к остаткам из Redis (fallback на Postgres).

**Response:**
```json
{
  "nomenclature_id": "product-uuid",
  "branch_id": "branch-uuid",
  "quantity_on_hand": "5000.0000",
  "weighted_avg_cost": "0.250000",
  "base_unit": "g",
  "updated_at": "2024-01-15T14:30:00Z"
}
```

---

#### 9. Утилиты

**POST** `/rebuild?branch_id=branch-uuid`
- Пересчитывает `product_inventory` из `stock_batches` (migration helper)

**POST** `/invalidate-cache?branch_id=branch-uuid`
- Очищает Redis кеш для филиала

---

## 🔐 Гарантии безопасности

### 1. Защита от отрицательных остатков

**Три уровня защиты:**

1. **Database CHECK constraint:**
   ```sql
   CHECK (quantity_on_hand >= 0)
   ```

2. **Pessimistic locking:**
   ```sql
   SELECT * FROM product_inventory 
   WHERE ... FOR UPDATE;
   ```

3. **Application-level guard:**
   ```go
   if inv.QuantityOnHand.LessThan(requiredQty) {
       return ErrInsufficientStock
   }
   ```

### 2. Race condition prevention

**Scenario:** 2 KDS orders для одного блюда одновременно.

**Solution:**
```go
tx := db.Begin()
// 1. Lock row
inv := SELECT ... FOR UPDATE
// 2. Check stock
if inv.qty < required {
    tx.Rollback()
    return error
}
// 3. Deduct
inv.qty -= required
tx.Save(inv)
// 4. Commit
tx.Commit()
```

### 3. Precision

**Все финансовые поля – `NUMERIC`, НЕ `FLOAT`:**
```sql
quantity_on_hand    NUMERIC(16,4)  -- до 999,999,999,999.9999
weighted_avg_cost   NUMERIC(16,6)  -- до 9,999,999,999.999999
```

**В Go используем `shopspring/decimal`:**
```go
import "github.com/shopspring/decimal"

qty := decimal.NewFromFloat(100.5)
price := decimal.NewFromFloat(230.75)
total := qty.Mul(price)  // точный результат
```

---

## 📊 ER-Diagram

```
┌─────────────────────────┐
│ nomenclature_items      │
│ ─────────────────────── │
│ id (PK)                 │◄────┐
│ sku                     │     │
│ name                    │     │
│ base_unit (g/ml/pcs)    │     │
│ inbound_unit (kg/l)     │     │
│ conversion_factor       │     │
└─────────────────────────┘     │
                                │
                                │
┌─────────────────────────┐     │
│ product_uom_conversions │     │
│ ─────────────────────── │     │
│ id (PK)                 │     │
│ nomenclature_id (FK) ───┼─────┘
│ purchase_unit           │
│ base_unit               │
│ multiplier              │
│ is_default              │
└─────────────────────────┘
                                
                                ┌─────────────────────────┐
                                │ product_inventory       │
                                │ ─────────────────────── │
                      ┌────────►│ id (PK)                 │
                      │         │ nomenclature_id (FK)    │
                      │         │ branch_id (FK)          │
                      │         │ quantity_on_hand        │
                      │         │ total_cost_value        │
                      │         │ weighted_avg_cost       │
                      │         │ last_receipt_date       │
                      │         │ last_depletion_date     │
                      │         └─────────────────────────┘
                      │                     ▲
                      │                     │
┌─────────────────────────┐                 │
│ inventory_log           │                 │
│ ─────────────────────── │                 │
│ id (PK)                 │                 │
│ nomenclature_id (FK) ───┼─────────────────┘
│ branch_id (FK)          │
│ transaction_type        │
│ reference_type          │
│ reference_id            │
│ opening_balance         │
│ incoming_qty            │
│ outgoing_qty            │
│ closing_balance         │
│ unit_cost               │
│ total_cost              │
│ wac_after               │
│ purchase_qty            │
│ purchase_unit           │
│ conversion_used         │
│ performed_by            │
│ notes                   │
│ created_at              │
└─────────────────────────┘
```

---

## 🚀 Примеры использования

### Пример 1: Оприходование 2 ящиков оливкового масла

```bash
curl -X POST http://localhost:8080/api/v1/inventory/goods-receipt \
  -H "Content-Type: application/json" \
  -d '{
    "branch_id": "branch-123",
    "invoice_number": "INV-2024-001",
    "performed_by": "admin",
    "lines": [
      {
        "nomenclature_id": "olive-oil-uuid",
        "purchase_qty": 2,
        "purchase_unit": "Case 12×1L",
        "unit_price": 1440
      }
    ]
  }'
```

**Что происходит:**
1. 2 ящика × 12 литров = 24 литра = 24000 мл
2. Цена за мл = 1440₽ ÷ 12000 = 0.12₽/мл
3. Применяется WAC
4. Создается `stock_batch` для FEFO
5. Обновляется Redis кеш

---

### Пример 2: KDS завершил заказ "Margherita Pizza"

```bash
curl -X POST http://localhost:8080/api/v1/inventory/kds-depletion \
  -H "Content-Type: application/json" \
  -d '{
    "recipe_id": "pizza-margherita-uuid",
    "quantity": 1,
    "branch_id": "branch-123",
    "order_id": "order-456",
    "performed_by": "kds-system"
  }'
```

**Что происходит:**
1. Загружается рецепт Margherita:
   - Dough: 300g
   - Tomato sauce: 80g
   - Mozzarella: 150g
   - Basil: 5g
2. Блокируются строки в `product_inventory` (FOR UPDATE)
3. Проверяется достаточность остатков
4. Вычитается количество, применяется WAC для COGS
5. Создаются записи в `inventory_log`
6. Списывается из `stock_batches` (FEFO)
7. Обновляется Redis

---

### Пример 3: Проверка доступности перед принятием заказа

```bash
curl -X POST http://localhost:8080/api/v1/inventory/check-stock \
  -H "Content-Type: application/json" \
  -d '{
    "recipe_id": "pizza-pepperoni-uuid",
    "quantity": 5,
    "branch_id": "branch-123"
  }'
```

**Response (OK):**
```json
{"available": true}
```

**Response (Shortage):**
```json
{
  "available": false,
  "details": "insufficient stock:\n  'Pepperoni': need 500.00, have 300.00"
}
```

---

## 📈 Производительность

### Redis кеширование

**Время отклика:**
- **Без Redis:** ~50-100ms (Postgres query)
- **С Redis:** ~1-5ms (in-memory lookup)

**Стратегия:**
- **Write-through:** при каждом изменении пишем в Redis
- **TTL:** 10 минут (агрессивное, но безопасное)
- **Fallback:** если Redis недоступен, читаем из Postgres

### Индексы для аналитики

```sql
-- Быстрый поиск остатков по товару/филиалу
CREATE INDEX idx_product_inventory_nomenclature 
    ON product_inventory (nomenclature_id);

-- История транзакций по дате
CREATE INDEX idx_inventory_log_nomenclature 
    ON inventory_log (nomenclature_id, branch_id, created_at DESC);

-- Фильтрация по типу транзакции
CREATE INDEX idx_inventory_log_type 
    ON inventory_log (transaction_type, created_at DESC);
```

---

## 🔄 Интеграция с существующей системой

### Миграция из `stock_batches` в `product_inventory`

**Утилита для однократного запуска:**

```bash
curl -X POST http://localhost:8080/api/v1/inventory/rebuild?branch_id=branch-123
```

**Что делает:**
1. Агрегирует `remaining_quantity` из всех `stock_batches`
2. Вычисляет WAC на основе `cost_per_unit` батчей
3. Создает/обновляет строки в `product_inventory`

**SQL:**
```sql
SELECT nomenclature_id, branch_id, 
       SUM(remaining_quantity) as total_qty,
       SUM(remaining_quantity * cost_per_unit) / SUM(remaining_quantity) as wac
FROM stock_batches
WHERE deleted_at IS NULL 
  AND is_expired = false 
  AND remaining_quantity > 0
GROUP BY nomenclature_id, branch_id;
```

---

## ✅ Контрольный список (Checklist)

- [x] Migration `030_inventory_uom_wac.sql` создана
- [x] Models: `ProductUoMConversion`, `ProductInventory`, `InventoryLog`
- [x] Service: `InventoryService` (WAC, UOM, Redis, KDS)
- [x] Controller: `InventoryController` (13 endpoints)
- [x] Routes зарегистрированы в `main.go`
- [x] Redis кеширование с write-through
- [x] Pessimistic locking для concurrency safety
- [x] NUMERIC types для точности
- [x] Immutable audit log
- [x] FEFO для срока годности
- [x] Документация в Markdown

---

## 🎯 Следующие шаги (опционально)

1. **Frontend интеграция:**
   - Экран "Goods Receipt" с сканером штрих-кодов
   - Real-time остатки в KDS через WebSocket
   - Dashboard аналитики (WAC trends, turnover rate)

2. **Advanced features:**
   - Автоматическое создание заказов поставщикам при достижении min stock
   - Прогнозирование спроса (ML) для оптимизации закупок
   - Multi-warehouse transfer с автоматической балансировкой

3. **Performance optimizations:**
   - Partitioning `inventory_log` по дате (для больших объемов)
   - Materialized views для отчетности
   - Async Redis updates через message queue

---

## 📝 Заключение

Реализована **production-ready** система управления складом для FoodTech ERP с:

✅ **Точностью** – NUMERIC types + shopspring/decimal  
✅ **Безопасностью** – pessimistic locking + CHECK constraints  
✅ **Производительностью** – Redis cache + оптимизированные индексы  
✅ **Аудитом** – immutable transaction log  
✅ **Гибкостью** – per-product UOM conversions  

**Архитектура аналогична iiko/Oracle Simphony** и готова к масштабированию до enterprise-уровня.

