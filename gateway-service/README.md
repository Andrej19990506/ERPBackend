# API Gateway Service

API Gateway - единая точка входа для всех микросервисов. Проверяет авторизацию через auth-service и роутит запросы к нужным сервисам.

## Архитектура

- **Единая точка входа** - все запросы идут через Gateway
- **Централизованная авторизация** - проверка токенов через auth-service (gRPC)
- **Роутинг** - направляет запросы к нужным микросервисам
- **Безопасность** - токены не передаются в микросервисы, только user context

## Структура (Best Practices)

```
gateway-service/
├── cmd/server/main.go          # Точка входа
├── internal/
│   ├── api/                    # HTTP handlers (только вызовы)
│   │   └── gateway_handler.go
│   ├── services/               # Бизнес-логика
│   │   ├── auth_service.go    # Клиент для auth-service
│   │   └── routing_service.go # Логика роутинга
│   ├── middleware/            # Middleware
│   │   └── auth.go            # Проверка токенов
│   ├── config/                # Конфигурация
│   │   └── config.go
│   └── clients/               # gRPC клиенты
│       └── auth_client.go     # Клиент для auth-service
├── proto/                      # gRPC proto (копия из auth-service)
└── Dockerfile
```

## Поток запроса

1. Client → Gateway (HTTP)
2. Gateway → Auth Service (gRPC) - проверка токена
3. Gateway → Target Service (HTTP) - проксирование запроса с user context
4. Target Service → Gateway → Client

