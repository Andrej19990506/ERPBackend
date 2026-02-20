# Integration Tests

Интеграционные тесты проверяют взаимодействие между компонентами (сервис + репозиторий + БД).

## Требования

- Запущенный PostgreSQL (через Docker)
- Переменная окружения `DATABASE_URL`

## Запуск

```bash
# С тегом integration
go test ./test/integration/... -v -tags=integration
```

## Примеры

- `order_integration_test.go` - создание и получение заказа через сервис и репозиторий

