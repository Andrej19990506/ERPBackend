# Интеграция Auth Service с основным сервером

## Принцип работы

**Auth Service** и **основной server** не зависят друг от друга напрямую. Они общаются только через API:

1. **HTTP API** - для авторизации пользователей
2. **gRPC API** - для проверки токенов в middleware

## Нет единой точки отказа

- ✅ Каждый сервис может работать независимо
- ✅ Auth-service может быть перезапущен без влияния на основной server
- ✅ Основной server может работать даже если auth-service временно недоступен (с fallback логикой)
- ✅ Нет прямых импортов между сервисами

## Интеграция в основной server

### 1. HTTP API для авторизации

Основной server вызывает auth-service для авторизации:

```go
// Пример вызова из основного server
resp, err := http.Post(
    "http://auth-service:8081/api/v1/auth/login",
    "application/json",
    bytes.NewBuffer(jsonData),
)
```

### 2. gRPC для проверки токенов

Основной server использует gRPC клиент для проверки токенов в middleware:

```go
// Создание gRPC клиента
conn, err := grpc.Dial("auth-service:50052", grpc.WithInsecure())
client := auth.NewAuthServiceClient(conn)

// Проверка токена
resp, err := client.ValidateToken(ctx, &auth.ValidateTokenRequest{
    Token: tokenString,
})
```

## Конфигурация

### Auth Service
```env
PORT=8081
GRPC_PORT=50052
DATABASE_URL=postgres://...
REDIS_URL=redis://...
JWT_SECRET=...
```

### Основной Server
```env
AUTH_SERVICE_URL=http://auth-service:8081
AUTH_SERVICE_GRPC=auth-service:50052
JWT_SECRET=... # Должен совпадать с auth-service
```

## Следующие шаги

1. Создать gRPC клиент в основном server
2. Обновить middleware для использования auth-service
3. Добавить fallback логику при недоступности auth-service
4. Настроить service discovery (если нужно)

