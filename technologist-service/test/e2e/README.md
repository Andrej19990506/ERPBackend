# E2E Tests

End-to-end тесты проверяют полный flow через HTTP API.

## Требования

- Запущенный сервис (через Docker)
- PostgreSQL
- Kafka (опционально)

## Запуск

```bash
# С тегом e2e
go test ./test/e2e/... -v -tags=e2e

# Или через Docker
docker-compose up -d technologist-service
go test ./test/e2e/... -v -tags=e2e
```

## Примеры

- `api_e2e_test.go` - полный flow создания рецепта через API

