# Technologist Service

Микросервис для управления рецептами и технолог-воркспейсом.

## Структура

```
technologist-service/
├── cmd/server/          # Точка входа
├── internal/
│   ├── api/            # HTTP handlers
│   ├── services/       # Бизнес-логика
│   ├── repositories/  # Доступ к БД
│   ├── models/        # Модели данных
│   ├── clients/       # gRPC клиенты для других сервисов
│   ├── events/        # Kafka publisher
│   ├── config/        # Конфигурация
│   ├── database/      # Подключение к БД
│   └── grpc/          # gRPC сервер
├── proto/             # Proto файлы
└── scripts/           # Вспомогательные скрипты
```

## Запуск

### Локально

```bash
# Установить зависимости
go mod download

# Запустить
go run cmd/server/main.go
```

### Docker

```bash
docker-compose up -d
```

## API Endpoints

- `GET /health` - Health check
- `GET /api/v1/technologist/dashboard` - Dashboard технолога
- `POST /api/v1/recipes` - Создание рецепта
- `GET /api/v1/recipes/:id` - Получение рецепта
- `PUT /api/v1/recipes/:id` - Обновление рецепта
- `DELETE /api/v1/recipes/:id` - Удаление рецепта

## События Kafka

- `recipe.created` - Рецепт создан
- `recipe.updated` - Рецепт обновлен
- `recipe.deleted` - Рецепт удален

## Конфигурация

См. `.env.example` для списка переменных окружения.

