# Анализ текущего состояния nomenclature-service

## ❌ Что НЕ соответствует best practices

### 1. Нет разделения на ingredients и dishes
**Требуется:**
- `POST /v1/nomenclature/ingredients` - для закупщика (создание ингредиентов)
- `POST /v1/nomenclature/dishes` - для маркетолога (создание блюд)

**Сейчас:**
- `POST /api/v1/inventory/nomenclature` - общий эндпоинт для всех

### 2. Нет разделения цен (sales_price vs cost_price)
**Требуется:**
- `sales_price` - цена продажи (может менять маркетолог)
- `cost_price` - себестоимость (может менять закупщик, read-only для маркетолога)

**Сейчас:**
- `LastPrice` - одна цена (может менять кто угодно)

### 3. Нет gRPC API для внутренней коммуникации
**Требуется:**
- `GetItemByID` - получение товара по ID
- `ValidatePizza` - проверка существования пиццы (для order-service)

**Сейчас:**
- Только HTTP API

### 4. Нет контроля прав доступа
**Требуется:**
- Проверка роли пользователя (закупщик, маркетолог, админ)
- Разделение прав на изменение разных полей

**Сейчас:**
- Нет проверки прав, любой может изменить что угодно

### 5. procurement-service работает напрямую с БД
**Требуется:**
- procurement-service должен вызывать nomenclature-service API

**Сейчас:**
- procurement-service имеет свой `NomenclatureService` и работает напрямую с БД

### 6. menu-service работает напрямую с БД
**Требуется:**
- menu-service должен вызывать nomenclature-service API

**Сейчас:**
- menu-service загружает данные напрямую из БД через GORM

## ✅ Что уже соответствует

1. **Один источник истины** - nomenclature-service существует как отдельный микросервис
2. **Разделение ответственности** - сервисы разбиты на маленькие компоненты
3. **Health check** - работает
4. **Docker** - добавлен в docker-compose

## 🔧 Что нужно доработать

### 1. Добавить разделение эндпоинтов
```go
// Для закупщика (ингредиенты)
POST /v1/nomenclature/ingredients
PATCH /v1/nomenclature/ingredients/:id

// Для маркетолога (блюда)
POST /v1/nomenclature/dishes
PATCH /v1/nomenclature/dishes/:id
```

### 2. Добавить разделение цен в модель
```go
type NomenclatureItem struct {
    // ...
    CostPrice  float64 `json:"cost_price"`  // Себестоимость (закупщик)
    SalesPrice float64 `json:"sales_price"` // Цена продажи (маркетолог)
    // ...
}
```

### 3. Добавить gRPC API
```protobuf
service NomenclatureService {
    rpc GetItemByID(GetItemByIDRequest) returns (NomenclatureItem);
    rpc ValidatePizza(ValidatePizzaRequest) returns (ValidatePizzaResponse);
    rpc GetItemBySKU(GetItemBySKURequest) returns (NomenclatureItem);
}
```

### 4. Добавить middleware для проверки прав
```go
// Проверка роли пользователя
func RequireRole(roles ...string) gin.HandlerFunc {
    // Проверка через auth-service
}
```

### 5. Обновить procurement-service
- Удалить прямой доступ к БД
- Добавить HTTP/gRPC клиент для nomenclature-service
- Вызывать API вместо прямых запросов

### 6. Обновить menu-service
- Удалить прямой доступ к БД
- Добавить HTTP/gRPC клиент для nomenclature-service
- Вызывать API вместо прямых запросов

## 📊 Сравнение

| Требование | Текущее состояние | Нужно |
|------------|-------------------|-------|
| Разделение эндпоинтов | ❌ Нет | ✅ Добавить |
| Разделение цен | ❌ Нет | ✅ Добавить |
| gRPC API | ❌ Нет | ✅ Добавить |
| Контроль прав | ❌ Нет | ✅ Добавить |
| procurement-service использует API | ❌ Нет (прямой доступ к БД) | ✅ Исправить |
| menu-service использует API | ❌ Нет (прямой доступ к БД) | ✅ Исправить |

## 🎯 Вывод

**Текущее состояние:** nomenclature-service создан, но **НЕ соответствует best practices**.

**Основные проблемы:**
1. Нет разделения прав доступа
2. Нет разделения эндпоинтов (ingredients vs dishes)
3. Нет разделения цен (cost_price vs sales_price)
4. Нет gRPC API
5. Другие сервисы работают напрямую с БД, а не через API

**Нужно доработать для соответствия best practices.**

