# Анализ Order Service - Что нужно скопировать

## 📋 Основные компоненты для order-service

### 1. API Layer (internal/api/)
- ✅ `order_controller.go` - HTTP контроллер заказов
- ✅ `grpc_order_server.go` - gRPC сервер для заказов (CreateOrder, CreateOrderFull)
- ✅ `erp_controller.go` - ERP контроллер (GetOrders, GetOrder, GetPendingOrders, MarkOrderProcessed)
- ✅ `order_inventory.go` - Интеграция заказов с инвентарем
- ✅ `kafka_ws_consumer.go` - Kafka consumer для заказов
- ✅ `kds_broadcast_subscriber.go` - Broadcast для KDS
- ✅ `kitchen_worker.go` - Kitchen worker для обработки заказов

### 2. Services Layer (internal/services/)
- ✅ `order_service.go` - Основная бизнес-логика заказов
- ✅ `slot_service.go` - Управление временными слотами
- ✅ `station_assignment_service.go` - Назначение станций

### 3. Models (internal/models/)
- ✅ `pizza.go` - **PizzaOrder** (основная модель заказа), **PizzaItem** (элементы заказа)
- ✅ `order_item_status.go` - **OrderItemStatus**, **OrderStationMapping** (статусы элементов заказа)
- ✅ `customer.go` - **Customer**, **CustomerAddress** (модель клиента)
- ✅ `station.go` - Станции кухни (нужны для назначения заказов)

### 4. Proto/gRPC (internal/proto/, internal/pb/)
- ✅ `proto/order.proto` - Proto определение для заказов
- ✅ `pb/order.pb.go` - Сгенерированный код
- ✅ `pb/order_grpc.pb.go` - gRPC сервис

### 5. Temporal Workflows (internal/temporal/)
- ✅ `workflows/order_scheduling.go` - Workflow для планирования заказов
- ✅ `activities/activate_order.go` - Активация заказа
- ✅ `activities/broadcast_kds.go` - Broadcast на KDS
- ✅ `client.go` - Temporal клиент
- ✅ `types/types.go` - Типы для Temporal

### 6. Utils (internal/utils/)
- ✅ `erp_keys.go` - Redis ключи для ERP (ERPActiveSetKey, etc.)
- ✅ `RedisClient` - Redis утилиты (SMembers, Set, Get, etc.)

### 7. Database (internal/database/)
- ✅ `postgres.go` - Подключение к PostgreSQL
- ✅ `redis.go` - Подключение к Redis (с Sentinel поддержкой)

### 8. Config (internal/config/)
- ✅ `config.go` - Конфигурация (Kafka, Redis, PostgreSQL, Temporal)

### 7. Routes (internal/api/routes/)
- ✅ Роуты из `routes.go` связанные с заказами:
  - `/api/v1/erp/orders` - POST, GET
  - `/api/v1/erp/orders/pending` - GET
  - `/api/v1/erp/orders/:id` - GET
  - `/api/v1/erp/orders/:id/processed` - POST

### 8. Зависимости
- ✅ Kafka (pizza-orders topic)
- ✅ Redis (хранение активных заказов)
- ✅ PostgreSQL (постоянное хранение)
- ✅ Temporal (планирование заказов)
- ✅ gRPC (для приема заказов)

## 🔄 Поток данных

1. **Создание заказа**:
   - gRPC `CreateOrder` → Kafka `pizza-orders` → Consumer → Redis + PostgreSQL

2. **Получение заказов**:
   - HTTP GET `/api/v1/erp/orders` → Redis/PostgreSQL

3. **Обновление статуса**:
   - HTTP PUT → Redis + PostgreSQL + Broadcast KDS

## 📦 Структура order-service

```
order-service/
├── cmd/server/main.go
├── internal/
│   ├── api/
│   │   ├── order_handler.go (HTTP handlers из order_controller.go)
│   │   ├── erp_handler.go (HTTP handlers из erp_controller.go)
│   │   ├── grpc_order_server.go (gRPC server)
│   │   ├── kafka_ws_consumer.go (Kafka consumer)
│   │   ├── kds_broadcast_subscriber.go (KDS broadcast)
│   │   ├── kitchen_worker.go (Kitchen worker)
│   │   ├── order_inventory.go (Интеграция с инвентарем)
│   │   └── routes.go
│   ├── services/
│   │   ├── order_service.go
│   │   ├── slot_service.go
│   │   └── station_assignment_service.go
│   ├── models/
│   │   ├── pizza.go (PizzaOrder, PizzaItem)
│   │   ├── order_item_status.go
│   │   ├── customer.go
│   │   └── station.go
│   ├── temporal/
│   │   ├── workflows/order_scheduling.go
│   │   ├── activities/activate_order.go
│   │   ├── activities/broadcast_kds.go
│   │   ├── client.go
│   │   └── types/types.go
│   ├── proto/order.proto
│   ├── pb/ (сгенерированный код)
│   ├── config/config.go
│   ├── database/postgres.go
│   ├── database/redis.go
│   └── utils/
│       └── erp_keys.go
└── Dockerfile
```

## 📝 Полный список файлов для копирования

### API Layer
1. `internal/api/order_controller.go` → `internal/api/order_handler.go`
2. `internal/api/erp_controller.go` → `internal/api/erp_handler.go` (только методы заказов)
3. `internal/api/grpc_order_server.go` → `internal/api/grpc_order_server.go`
4. `internal/api/kafka_ws_consumer.go` → `internal/api/kafka_ws_consumer.go`
5. `internal/api/kds_broadcast_subscriber.go` → `internal/api/kds_broadcast_subscriber.go`
6. `internal/api/kitchen_worker.go` → `internal/api/kitchen_worker.go`
7. `internal/api/order_inventory.go` → `internal/api/order_inventory.go`

### Services
1. `internal/services/order_service.go` → `internal/services/order_service.go`
2. `internal/services/slot_service.go` → `internal/services/slot_service.go`
3. `internal/services/station_assignment_service.go` → `internal/services/station_assignment_service.go`

### Models
1. `internal/models/pizza.go` → `internal/models/pizza.go` (только PizzaOrder, PizzaItem)
2. `internal/models/order_item_status.go` → `internal/models/order_item_status.go`
3. `internal/models/customer.go` → `internal/models/customer.go`
4. `internal/models/station.go` → `internal/models/station.go`

### Temporal
1. `internal/temporal/workflows/order_scheduling.go` → `internal/temporal/workflows/order_scheduling.go`
2. `internal/temporal/activities/activate_order.go` → `internal/temporal/activities/activate_order.go`
3. `internal/temporal/activities/broadcast_kds.go` → `internal/temporal/activities/broadcast_kds.go`
4. `internal/temporal/client.go` → `internal/temporal/client.go`
5. `internal/temporal/types/types.go` → `internal/temporal/types/types.go`

### Proto/gRPC
1. `internal/proto/order.proto` → `internal/proto/order.proto`
2. `internal/pb/order.pb.go` → `internal/pb/order.pb.go` (или сгенерировать)
3. `internal/pb/order_grpc.pb.go` → `internal/pb/order_grpc.pb.go` (или сгенерировать)

### Utils & Config
1. `internal/utils/erp_keys.go` → `internal/utils/erp_keys.go`
2. `internal/config/config.go` → `internal/config/config.go` (адаптировать)
3. `internal/database/postgres.go` → `internal/database/postgres.go`
4. `internal/database/redis.go` → `internal/database/redis.go`

## ⚠️ Важно

1. **Не копировать auth логику** - используем auth-service через Gateway
2. **Kafka consumer** - должен быть в order-service
3. **Temporal workflows** - для планирования заказов
4. **Redis** - для активных заказов (быстрый доступ)
5. **PostgreSQL** - для постоянного хранения

## 🔧 Что нужно адаптировать

### 1. Импорты
- Изменить `zephyrvpn/server` → `zephyrvpn/order-service`
- Убрать зависимости от auth (использовать Gateway headers)

### 2. Middleware
- Убрать JWT проверку (Gateway уже проверил)
- Использовать `X-User-ID`, `X-User-Role` из headers

### 3. Зависимости от других сервисов
- **Inventory Service** - проверка остатков (пока может быть заглушка)
- **Stock Service** - проверка склада (может быть в order-service или отдельный сервис)

### 4. Конфигурация
- Убрать auth-related конфиг
- Оставить: Kafka, Redis, PostgreSQL, Temporal, gRPC порт

### 5. Routes
- Убрать auth middleware
- Использовать Gateway headers для проверки прав

## 📊 Зависимости между компонентами

```
order-service
├── Kafka (pizza-orders topic) - для получения заказов
├── Redis - для активных заказов
├── PostgreSQL - для постоянного хранения
├── Temporal - для планирования заказов
└── Gateway - для авторизации (через headers)
```

## 🚀 План действий

1. ✅ Создать workspace `order-service`
2. ✅ Скопировать файлы по списку выше
3. ✅ Адаптировать импорты и зависимости
4. ✅ Убрать auth логику
5. ✅ Настроить конфигурацию
6. ✅ Создать Dockerfile
7. ✅ Добавить в docker-compose.yml
8. ✅ Протестировать

