# Order Service

Микросервис для управления заказами. Отвечает **ТОЛЬКО** за создание, хранение и минимальную валидацию заказов.

## Ответственность

Order-service занимается:
- ✅ Созданием заказа (CreateOrder)
- ✅ Хранением заказа (PostgreSQL + Redis)
- ✅ Получением заказа (GetOrder)
- ✅ Обновлением статуса заказа (UpdateOrderStatus)
- ✅ Минимальной валидацией (структура, обязательные поля)

Order-service **НЕ** занимается:
- ❌ Проверкой остатков (inventory-service)
- ❌ Назначением станций (kitchen-service)
- ❌ Планированием слотов (scheduling-service)
- ❌ Активацией заказов (scheduling-service)
- ❌ Фильтрацией по ролям (gateway-service)
- ❌ Уведомлениями (notification-service)

## Архитектура

- **gRPC** - прием заказов (CreateOrder, CreateOrderFull)
- **HTTP** - получение и обновление заказов (GET, PUT)
- **Kafka** - асинхронная обработка заказов (pizza-orders topic)
- **Redis** - хранение активных заказов (быстрый доступ)
- **PostgreSQL** - постоянное хранение заказов

## Структура

```
order-service/
├── cmd/server/main.go
├── internal/
│   ├── api/          # HTTP и gRPC handlers
│   ├── services/     # Бизнес-логика (только OrderService)
│   ├── models/       # Модели данных
│   ├── repositories/ # Доступ к данным (PostgreSQL, Redis)
│   ├── proto/        # Proto файлы
│   ├── pb/           # Сгенерированный gRPC код
│   ├── config/       # Конфигурация
│   ├── database/     # Подключения к БД
│   └── utils/        # Утилиты
└── Dockerfile
```

## Зависимости

- Kafka (pizza-orders topic)
- Redis (активные заказы)
- PostgreSQL (постоянное хранение)
- Gateway (авторизация через headers)

## API

### gRPC

- `CreateOrder` - создание заказа
- `CreateOrderFull` - создание полного заказа (несколько позиций)

### HTTP

- `GET /api/v1/orders/:id` - получение заказа
- `PUT /api/v1/orders/:id/status` - обновление статуса заказа
