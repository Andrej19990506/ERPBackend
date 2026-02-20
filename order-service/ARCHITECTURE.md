# Архитектура Order Service (Best Practices)

## Принципы

1. **Dependency Injection** - все зависимости через конструкторы
2. **Интерфейсы** - для всех внешних зависимостей (БД, Redis, Kafka, etc.)
3. **Разделение слоев**:
   - **API Layer** - только HTTP/gRPC handlers (вызовы сервисов)
   - **Service Layer** - бизнес-логика (интерфейсы для тестирования)
   - **Repository Layer** - доступ к данным (интерфейсы для моков)
4. **Тестируемость** - легко мокать все зависимости

## Структура

```
order-service/
├── cmd/server/main.go          # Dependency injection, инициализация
├── internal/
│   ├── api/                    # HTTP/gRPC handlers (только вызовы)
│   │   ├── handlers/          # HTTP handlers
│   │   ├── grpc/              # gRPC handlers
│   │   └── routes.go          # Роутинг
│   ├── services/              # Бизнес-логика (интерфейсы)
│   │   ├── order_service.go   # OrderService interface + impl
│   │   ├── slot_service.go    # SlotService interface + impl
│   │   └── station_service.go # StationService interface + impl
│   ├── repositories/          # Доступ к данным (интерфейсы)
│   │   ├── order_repo.go      # OrderRepository interface + impl
│   │   └── redis_repo.go      # RedisRepository interface + impl
│   ├── clients/               # Внешние клиенты (интерфейсы)
│   │   ├── kafka_client.go    # KafkaClient interface + impl
│   │   └── temporal_client.go # TemporalClient interface + impl
│   ├── models/                # Модели данных
│   └── config/                # Конфигурация
```

## Dependency Injection

Все зависимости передаются через конструкторы:

```go
// Service получает интерфейсы, не конкретные реализации
type OrderService struct {
    orderRepo OrderRepository
    redisRepo RedisRepository
    kafkaClient KafkaClient
}
```

## Интерфейсы для тестирования

```go
// Легко создать мок для тестов
type OrderRepository interface {
    SaveOrder(ctx context.Context, order *models.PizzaOrder) error
    GetOrder(ctx context.Context, id string) (*models.PizzaOrder, error)
}
```

