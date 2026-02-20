# E2E Tests

End-to-end тесты проверяют полный flow через HTTP API.

## Требования

- Запущенный сервис (через Docker)
- PostgreSQL
- Gateway-service (для авторизации, опционально)

## Запуск

```bash
# С тегом e2e
go test ./test/e2e/... -v -tags=e2e

# Или через Docker
docker-compose up -d order-service
go test ./test/e2e/... -v -tags=e2e
```

## Переменные окружения

- `E2E_BASE_URL` - базовый URL сервиса (по умолчанию: http://localhost:8082)
- `AUTH_SERVICE_URL` - URL gateway-service для авторизации (по умолчанию: http://gateway-service:8080)
- `TEST_USERNAME` - имя пользователя для тестов (по умолчанию: technologist)
- `TEST_PASSWORD` - пароль для тестов (по умолчанию: test123)

## Примеры

- `order_e2e_test.go` - полный flow создания заказа через API

