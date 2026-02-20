# Slot Service

Микросервис для управления временными слотами (Capacity-Based Slot Scheduling) для заказов пиццерии.

## Архитектура

### Ответственность:
- **Capacity-Based Slot Scheduling** - управление временными слотами (15 минут)
- **Назначение заказов на слоты** - атомарное бронирование места в слоте
- **Проверка загрузки слотов** - по сумме заказов в рублях (не по количеству)
- **Управление планами слотов** - delivery_plan и pickup_plan для каждого слота
- **Проверка рабочих часов** - валидация слотов в рамках рабочего времени
- **История слотов** - отслеживание прошедших, текущих и будущих слотов

### Что НЕ делает:
- ❌ Создание заказов → это делает `order-service`
- ❌ Маршрутизация заказов → это делает `routing-service`
- ❌ Управление филиалами → это делает `organization-service`

## Масштабирование

### Горизонтальное масштабирование:
1. **Stateless сервис** - можно запускать несколько инстансов
2. **Redis для атомарности** - Lua scripts для атомарных операций
3. **PostgreSQL для персистентности** - планы слотов хранятся в БД
4. **Kafka для событий** - публикация событий о слотах

### Вертикальное масштабирование:
1. **Оптимизация Lua scripts** - минимизация операций в Redis
2. **Connection Pooling** - пул соединений к БД и Redis
3. **Кэширование** - агрессивное кэширование информации о слотах

## API

### HTTP REST

#### Slots:
```
GET    /api/v1/slots                    # Все слоты (прошедшие, текущие, будущие)
GET    /api/v1/slots/:id                # Информация о конкретном слоте
POST   /api/v1/slots/assign             # Назначить заказ на слот
DELETE /api/v1/slots/release/:order_id  # Освободить место в слоте
PUT    /api/v1/slots/:id/plan           # Установить план для слота (delivery_plan, pickup_plan)
PUT    /api/v1/slots/:id/disable         # Отключить слот
PUT    /api/v1/slots/:id/enable          # Включить слот
GET    /api/v1/slots/config             # Получить конфигурацию (max_capacity, slot_duration)
PUT    /api/v1/slots/config             # Обновить конфигурацию
```

#### Health:
```
GET    /health                          # Health check
```

### gRPC

```protobuf
service SlotService {
  // AssignSlot назначает заказ на слот
  rpc AssignSlot(AssignSlotRequest) returns (AssignSlotResponse);
  
  // GetSlot получает информацию о слоте
  rpc GetSlot(GetSlotRequest) returns (SlotResponse);
  
  // GetAllSlots получает все слоты
  rpc GetAllSlots(GetAllSlotsRequest) returns (GetAllSlotsResponse);
  
  // ReleaseSlot освобождает место в слоте
  rpc ReleaseSlot(ReleaseSlotRequest) returns (ReleaseSlotResponse);
  
  // SetSlotPlan устанавливает план для слота
  rpc SetSlotPlan(SetSlotPlanRequest) returns (SetSlotPlanResponse);
  
  // GetSlotConfig получает конфигурацию
  rpc GetSlotConfig(GetSlotConfigRequest) returns (SlotConfigResponse);
  
  // UpdateSlotConfig обновляет конфигурацию
  rpc UpdateSlotConfig(UpdateSlotConfigRequest) returns (SlotConfigResponse);
}
```

## Зависимости

- **PostgreSQL** - персистентное хранение планов слотов (`slot_plans` таблица)
- **Redis** - атомарные операции через Lua scripts, кэширование
- **Kafka** (опционально) - публикация событий о слотах

## Порт

- **HTTP**: 8091
- **gRPC**: 50060

## Алгоритм Capacity-Based Slot Scheduling

### Основные принципы:

1. **Слоты по 15 минут** - фиксированная длительность
2. **Загрузка по сумме** - считаем сумму заказов в рублях, не количество
3. **Максимальная емкость** - лимит на слот (по умолчанию 10000₽)
4. **Атомарность** - все операции через Redis Lua scripts
5. **Рабочие часы** - слоты только в рамках рабочего времени

### Логика назначения:

1. Вычисляем ближайший будущий слот (который еще не начался)
2. Проверяем "ближняк" - если до конца текущего слота < 8 минут, перелетаем на следующий
3. Проверяем загрузку слота (сумма всех заказов)
4. Если слот переполнен - переходим к следующему
5. Атомарно резервируем место через Lua script
6. Вычисляем `visible_at` - за 30 минут до начала слота (или с начала слота для "ближняка")

### Расчет VisibleAt:

- **Обычный заказ**: `visible_at = slot_start - 30 минут`
- **Ближняк** (до начала < 30 минут): `visible_at = slot_start`

## События Kafka

### Топики:
- `slot.assigned` - заказ назначен на слот
- `slot.released` - место в слоте освобождено
- `slot.plan.updated` - план слота обновлен
- `slot.disabled` - слот отключен
- `slot.enabled` - слот включен
- `slot.config.updated` - конфигурация обновлена

## Конфигурация

### Переменные окружения:

```env
# Server
PORT=8091
GRPC_PORT=50060
ENVIRONMENT=development

# Database
DATABASE_URL=postgres://user:password@postgres:5432/pizza_db?sslmode=disable

# Redis
REDIS_URL=redis://redis-master:6379
REDIS_SENTINEL_ADDRS=redis-sentinel-1:26379,redis-sentinel-2:26379,redis-sentinel-3:26379
REDIS_MASTER_NAME=mymaster

# Kafka (опционально)
KAFKA_BROKERS=kafka:9092
KAFKA_USERNAME=
KAFKA_PASSWORD=
KAFKA_CACERT=

# Slot Configuration
SLOT_DURATION_MINUTES=15
MAX_CAPACITY_PER_SLOT=10000
OPEN_HOUR=9
OPEN_MIN=0
CLOSE_HOUR=22
CLOSE_MIN=0
TIMEZONE=UTC

# Cache
CACHE_TTL_SECONDS=3600
```

## Структура проекта

```
slot-service/
├── cmd/
│   └── server/
│       └── main.go              # Entry point
├── internal/
│   ├── api/
│   │   ├── slot_handler.go      # HTTP handlers
│   │   └── routes.go             # HTTP routes
│   ├── config/
│   │   └── config.go             # Configuration loading
│   ├── database/
│   │   ├── database.go           # PostgreSQL connection
│   │   └── redis.go              # Redis connection
│   ├── grpc/
│   │   └── slot_server.go        # gRPC server implementation
│   ├── models/
│   │   ├── slot.go               # Slot model
│   │   └── slot_plan.go          # SlotPlan model
│   ├── services/
│   │   ├── slot_service.go       # Core business logic
│   │   └── slot_service_interface.go
│   └── utils/
│       └── redis_lua.go          # Redis Lua scripts
├── proto/
│   └── slot.proto                # Protobuf definitions
├── scripts/
│   └── generate-proto.ps1        # Proto generation script
├── test/
│   ├── e2e/
│   │   └── slot_e2e_test.go      # E2E tests
│   └── helpers/
│       └── test_client.go        # Test helpers
├── Dockerfile
├── go.mod
├── go.sum
├── README.md
└── ARCHITECTURE.md                # Detailed architecture
```

