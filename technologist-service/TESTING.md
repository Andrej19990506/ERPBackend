# Testing Guide для Technologist Service

## Структура тестов

```
technologist-service/
├── internal/
│   ├── api/
│   │   ├── handlers.go
│   │   └── handlers_test.go          # Unit тесты для HTTP handlers
│   ├── services/
│   │   ├── recipe_service.go
│   │   └── recipe_service_test.go     # Unit тесты для бизнес-логики
│   ├── repositories/
│   │   └── *_repository_test.go       # Unit тесты для репозиториев
│   └── ...
├── test/
│   ├── integration/                   # Интеграционные тесты
│   │   ├── recipe_integration_test.go
│   │   └── dashboard_integration_test.go
│   ├── e2e/                          # End-to-end тесты
│   │   └── api_e2e_test.go
│   ├── fixtures/                     # Тестовые данные
│   │   ├── recipes.json
│   │   └── ingredients.json
│   └── helpers/                      # Вспомогательные функции
│       ├── test_db.go
│       └── test_client.go
└── testdata/                         # Тестовые файлы (изображения, документы)
    └── recipes/
```

## Типы тестов

### 1. Unit тесты (`*_test.go` рядом с кодом)
- **Где**: `internal/**/*_test.go`
- **Что тестируют**: Отдельные функции, методы, сервисы
- **БД**: SQLite in-memory
- **Зависимости**: Моки для внешних сервисов

**Примеры:**
- `internal/services/recipe_service_test.go` - тесты для RecipeService
- `internal/api/handlers_test.go` - тесты для HTTP handlers
- `internal/repositories/recipe_repository_test.go` - тесты для репозиториев

### 2. Интеграционные тесты (`test/integration/`)
- **Где**: `test/integration/*_test.go`
- **Что тестируют**: Взаимодействие между компонентами (сервис + репозиторий + БД)
- **БД**: PostgreSQL (через Docker)
- **Зависимости**: Моки для внешних gRPC сервисов

**Примеры:**
- `test/integration/recipe_integration_test.go` - создание рецепта с сохранением в БД
- `test/integration/dashboard_integration_test.go` - получение dashboard данных

### 3. E2E тесты (`test/e2e/`)
- **Где**: `test/e2e/*_test.go`
- **Что тестируют**: Полный flow через HTTP API
- **БД**: PostgreSQL (через Docker)
- **Зависимости**: Реальные или мокированные внешние сервисы

**Примеры:**
- `test/e2e/api_e2e_test.go` - полный flow создания рецепта через API

## Запуск тестов

### Unit тесты (локально)
```bash
go test ./internal/... -v
```

### Unit тесты (в Docker)
```bash
docker-compose --profile test run --rm technologist-service-test
```

### Интеграционные тесты
```bash
# Требуется запущенный PostgreSQL
go test ./test/integration/... -v -tags=integration
```

### E2E тесты
```bash
# Требуется запущенный сервис
go test ./test/e2e/... -v -tags=e2e
```

### Все тесты
```bash
go test ./... -v
```

## Теги для тестов

Используем build tags для разделения типов тестов:

- `//go:build unit` - unit тесты (по умолчанию)
- `//go:build integration` - интеграционные тесты
- `//go:build e2e` - E2E тесты

**Пример:**
```go
//go:build integration

package integration

import "testing"

func TestRecipeIntegration(t *testing.T) {
    // ...
}
```

## Тестовые утилиты

### `test/helpers/test_db.go`
```go
package helpers

import (
    "gorm.io/driver/postgres"
    "gorm.io/gorm"
)

// SetupTestDB создает тестовую БД PostgreSQL
func SetupTestDB() (*gorm.DB, error) {
    // ...
}
```

### `test/helpers/test_client.go`
```go
package helpers

import "net/http"

// NewTestClient создает HTTP клиент для тестов
func NewTestClient(baseURL string) *http.Client {
    // ...
}
```

## Best Practices

1. **Изоляция**: Каждый тест должен быть независимым
2. **Очистка**: После теста очищать данные (truncate таблиц)
3. **Моки**: Использовать моки для внешних сервисов (gRPC, Kafka)
4. **Фикстуры**: Использовать фикстуры для тестовых данных
5. **Имена**: Понятные имена тестов (`TestRecipeService_CreateRecipe_WithValidData`)
6. **Покрытие**: Стремиться к 80%+ покрытию кода

## Примеры

### Unit тест (сервис)
```go
func TestRecipeService_CreateRecipe(t *testing.T) {
    db := setupTestDB(t)
    service := NewRecipeService(db, nil)
    
    recipe := &models.Recipe{
        Name: "Маргарита",
        // ...
    }
    
    created, err := service.CreateRecipe(context.Background(), recipe)
    require.NoError(t, err)
    assert.NotEmpty(t, created.ID)
}
```

### Интеграционный тест
```go
//go:build integration

func TestRecipeIntegration_CreateAndGet(t *testing.T) {
    db := helpers.SetupTestDB(t)
    service := NewRecipeService(db, nil)
    
    // Создаем рецепт
    recipe := &models.Recipe{...}
    created, err := service.CreateRecipe(ctx, recipe)
    require.NoError(t, err)
    
    // Получаем рецепт
    retrieved, err := service.GetRecipe(created.ID)
    require.NoError(t, err)
    assert.Equal(t, created.ID, retrieved.ID)
}
```

## CI/CD

Тесты запускаются автоматически:
- **Unit тесты**: При каждом коммите (быстро)
- **Интеграционные тесты**: При PR (требуют БД)
- **E2E тесты**: Перед релизом (полный flow)
