# Integration Tests

Интеграционные тесты проверяют взаимодействие между компонентами.

## Требования

- PostgreSQL (через Docker)
- Переменная окружения `TEST_DATABASE_URL`

## Запуск

```bash
# С тегом integration
go test ./test/integration/... -v -tags=integration

# Или через Docker
docker-compose --profile test run --rm technologist-service-test go test ./test/integration/... -v -tags=integration
```

## Примеры

- `recipe_integration_test.go` - создание и получение рецептов через БД
- `dashboard_integration_test.go` - получение dashboard данных

