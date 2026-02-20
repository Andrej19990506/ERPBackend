# Стандартная структура тестов для всех микросервисов

Этот документ описывает единую структуру тестов, которую нужно применять ко всем микросервисам.

## Структура папок

```
<service-name>/
├── internal/
│   ├── api/
│   │   ├── handlers.go
│   │   └── handlers_test.go          # Unit тесты для HTTP handlers
│   ├── services/
│   │   ├── <service>_service.go
│   │   └── <service>_service_test.go # Unit тесты для бизнес-логики
│   ├── repositories/
│   │   └── *_repository_test.go      # Unit тесты для репозиториев
│   └── ...
├── test/
│   ├── integration/                  # Интеграционные тесты
│   │   ├── README.md
│   │   └── *_integration_test.go
│   ├── e2e/                          # End-to-end тесты
│   │   ├── README.md
│   │   └── *_e2e_test.go
│   ├── fixtures/                     # Тестовые данные
│   │   ├── README.md
│   │   └── *.json
│   └── helpers/                      # Вспомогательные функции
│       ├── test_db.go
│       └── test_client.go
├── testdata/                         # Тестовые файлы (изображения, документы)
├── TESTING.md                        # Документация по тестированию
└── Dockerfile.test                   # Dockerfile для запуска тестов
```

## Типы тестов

### 1. Unit тесты
- **Расположение**: `internal/**/*_test.go`
- **БД**: SQLite in-memory
- **Зависимости**: Моки
- **Запуск**: `go test ./internal/... -v`

### 2. Интеграционные тесты
- **Расположение**: `test/integration/*_test.go`
- **Тег**: `//go:build integration`
- **БД**: PostgreSQL (Docker)
- **Запуск**: `go test ./test/integration/... -v -tags=integration`

### 3. E2E тесты
- **Расположение**: `test/e2e/*_test.go`
- **Тег**: `//go:build e2e`
- **БД**: PostgreSQL (Docker)
- **Запуск**: `go test ./test/e2e/... -v -tags=e2e`

## Обязательные файлы

### 1. `TESTING.md`
Документация по тестированию для конкретного сервиса.

### 2. `Dockerfile.test`
Dockerfile для запуска тестов в изолированном окружении.

### 3. `test/helpers/test_db.go`
Утилиты для настройки тестовой БД.

### 4. `test/helpers/test_client.go`
Утилиты для создания HTTP клиентов.

## Makefile команды

Каждый сервис должен иметь следующие команды в Makefile:

```makefile
test              # Все тесты
test-unit         # Unit тесты
test-integration  # Интеграционные тесты
test-e2e          # E2E тесты
test-docker       # Тесты в Docker
test-coverage     # Покрытие кода
```

## Docker Compose

В `server/docker-compose.yml` для каждого сервиса должен быть тестовый сервис:

```yaml
<service-name>-test:
  build:
    context: ../<service-name>
    dockerfile: Dockerfile.test
  profiles:
    - test
  volumes:
    - go-mod-cache:/go/pkg/mod
```

## Best Practices

1. **Изоляция**: Каждый тест независим
2. **Очистка**: После теста очищать данные
3. **Моки**: Для внешних сервисов (gRPC, Kafka)
4. **Фикстуры**: Для тестовых данных
5. **Имена**: Понятные имена тестов
6. **Покрытие**: Стремиться к 80%+

## Примеры

См. `technologist-service/TESTING.md` для детального примера.

