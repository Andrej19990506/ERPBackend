# Testing Guide для Order Service

## Структура тестов

```
order-service/
├── internal/
│   ├── api/
│   │   └── handlers/
│   │       ├── order_handler.go
│   │       └── order_handler_test.go    # Unit тесты для HTTP handlers
│   ├── services/
│   │   ├── order_service.go
│   │   └── order_service_test.go        # Unit тесты для бизнес-логики
│   ├── repositories/
│   │   └── *_repository_test.go          # Unit тесты для репозиториев
│   └── ...
├── test/
│   ├── integration/                      # Интеграционные тесты
│   │   ├── order_integration_test.go
│   │   └── README.md
│   ├── e2e/                              # End-to-end тесты
│   │   ├── order_e2e_test.go
│   │   └── README.md
│   └── helpers/                          # Вспомогательные функции
│       ├── test_db.go
│       ├── test_client.go
│       └── auth_helper.go
└── testdata/                             # Тестовые файлы
```

## Типы тестов

### 1. Unit тесты (`*_test.go` рядом с кодом)
- **Где**: `internal/**/*_test.go`
- **Что тестируют**: Отдельные функции, методы, сервисы
- **БД**: Моки (testify/mock)
- **Зависимости**: Моки для внешних сервисов

**Примеры:**
- `internal/services/order_service_test.go` - тесты для OrderService
- `internal/api/handlers/order_handler_test.go` - тесты для HTTP handlers

### 2. Интеграционные тесты (`test/integration/`)
- **Где**: `test/integration/*_test.go`
- **Что тестируют**: Взаимодействие между компонентами (сервис + репозиторий + БД)
- **БД**: PostgreSQL (через Docker)
- **Зависимости**: Моки для внешних gRPC сервисов

**Примеры:**
- `test/integration/order_integration_test.go` - создание заказа с сохранением в БД

### 3. E2E тесты (`test/e2e/`)
- **Где**: `test/e2e/*_test.go`
- **Что тестируют**: Полный flow через HTTP API
- **БД**: PostgreSQL (через Docker)
- **Зависимости**: Реальные или мокированные внешние сервисы

**Примеры:**
- `test/e2e/order_e2e_test.go` - полный flow создания заказа через API

## Запуск тестов

### Unit тесты (локально)
```bash
go test ./internal/... -v
```

### Unit тесты (в Docker)
```bash
docker-compose --profile test run --rm order-service-test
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

func TestOrderIntegration(t *testing.T) {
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
func SetupTestDB(t *testing.T) (*gorm.DB, error) {
    // ...
}
```

### `test/helpers/test_client.go`
```go
package helpers

import "net/http"

// NewTestClient создает HTTP клиент для тестов
func NewTestClient() *TestClient {
    // ...
}
```

### `test/helpers/auth_helper.go`
```go
package helpers

// GetAuthTokenFromLogin получает токен через gateway-service
func GetAuthTokenFromLogin(baseURL, username, password string) (string, error) {
    // ...
}
```

## Best Practices

1. **Изоляция**: Каждый тест должен быть независимым
2. **Очистка**: После теста очищать данные (truncate таблиц)
3. **Моки**: Использовать моки для внешних сервисов (gRPC, Kafka)
4. **Фикстуры**: Использовать фикстуры для тестовых данных
5. **Имена**: Понятные имена тестов (`TestOrderService_CreateOrder_WithValidData`)
6. **Покрытие**: Стремиться к 80%+ покрытию кода

## Примеры

### Unit тест (сервис)
```go
func TestOrderService_CreateOrder(t *testing.T) {
    mockOrderRepo := new(MockOrderRepository)
    mockRedisRepo := new(MockRedisRepository)
    service := NewOrderService(mockOrderRepo, mockRedisRepo)
    
    order := &models.PizzaOrder{
        ID: "test-123",
        Items: []models.PizzaItem{
            {PizzaName: "Маргарита", Quantity: 1, Price: 500},
        },
        TotalPrice: 500,
    }
    
    mockOrderRepo.On("SaveOrder", mock.Anything, order).Return(nil)
    mockRedisRepo.On("SaveActiveOrder", mock.Anything, order).Return(nil)
    
    err := service.CreateOrder(context.Background(), order)
    require.NoError(t, err)
    mockOrderRepo.AssertExpectations(t)
}
```

### Интеграционный тест
```go
//go:build integration

func TestOrderIntegration_CreateAndGet(t *testing.T) {
    db := helpers.SetupTestDB(t)
    defer helpers.CleanupTestDB(t, db)
    
    orderRepo := repositories.NewOrderRepository(db)
    orderService := services.NewOrderService(orderRepo, nil)
    
    // Создаем заказ
    order := &models.PizzaOrder{...}
    err := orderService.CreateOrder(ctx, order)
    require.NoError(t, err)
    
    // Получаем заказ
    retrieved, err := orderService.GetOrder(ctx, order.ID)
    require.NoError(t, err)
    assert.Equal(t, order.ID, retrieved.ID)
}
```

### E2E тест
```go
//go:build e2e

func TestOrderE2E_CreateGetUpdate(t *testing.T) {
    client := helpers.NewTestClient()
    
    // Создаем заказ через HTTP API
    createReq := map[string]interface{}{...}
    body, _ := json.Marshal(createReq)
    resp, err := client.Post(
        "http://localhost:8082/api/v1/orders",
        "application/json",
        bytes.NewBuffer(body),
    )
    require.NoError(t, err)
    require.Equal(t, http.StatusCreated, resp.StatusCode)
    
    // Получаем заказ
    getResp, err := client.Get("http://localhost:8082/api/v1/orders/test-123")
    require.NoError(t, err)
    require.Equal(t, http.StatusOK, getResp.StatusCode)
}
```

## Моки интерфейсов

Используем библиотеку `testify/mock`:

```go
type MockOrderRepository struct {
    mock.Mock
}

func (m *MockOrderRepository) SaveOrder(ctx context.Context, order *models.PizzaOrder) error {
    args := m.Called(ctx, order)
    return args.Error(0)
}
```

## CI/CD

Тесты запускаются автоматически:
- **Unit тесты**: При каждом коммите (быстро)
- **Интеграционные тесты**: При PR (требуют БД)
- **E2E тесты**: Перед релизом (полный flow)

## Переменные окружения для тестов

### E2E тесты
- `E2E_BASE_URL` - базовый URL сервиса (по умолчанию: http://localhost:8082)
- `AUTH_SERVICE_URL` - URL gateway-service (по умолчанию: http://gateway-service:8080)
- `TEST_USERNAME` - имя пользователя (по умолчанию: technologist)
- `TEST_PASSWORD` - пароль (по умолчанию: test123)

### Интеграционные тесты
- `DATABASE_URL` - URL PostgreSQL (по умолчанию: postgres://pizza_admin:pizza_secure_pass_2024@localhost:5432/pizza_db?sslmode=disable)
