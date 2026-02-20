# План миграции Technologist Service в микросервис

**Дата создания:** 2025-01-XX  
**Статус:** 🟡 В процессе  
**Приоритет:** Высокий

---

## 📋 ОГЛАВЛЕНИЕ

1. [Текущее состояние](#текущее-состояние)
2. [Цели миграции](#цели-миграции)
3. [Что выносим](#что-выносим)
4. [Архитектура микросервиса](#архитектура-микросервиса)
5. [API Endpoints](#api-endpoints)
6. [Модели данных](#модели-данных)
7. [Зависимости](#зависимости)
8. [События Kafka](#события-kafka)
9. [План миграции по шагам](#план-миграции-по-шагам)
10. [Тестирование](#тестирование)
11. [Риски и митигация](#риски-и-митигация)

---

## 🎯 ТЕКУЩЕЕ СОСТОЯНИЕ

### Что есть в монолите

**Сервисы:**
- `TechnologistService` (682 строки) - dashboard, аналитика, отчеты
- `RecipeService` (1118 строк) - CRUD рецептов, создание меню-айтемов
- `RecipeExplosionService` (437 строк) - расчет потребности в ингредиентах

**Контроллеры:**
- `TechnologistController` (895 строк) - все API endpoints

**Модели:**
- `Recipe` - рецепты
- `RecipeIngredient` - ингредиенты рецепта
- `RecipeNode` - дерево рецептов (папки)
- `RecipeVersion` - версии рецептов
- `TrainingMaterial` - обучающие материалы
- `RecipeExam` - экзамены по рецептам
- `PizzaExtra` - допы к пиццам
- `ProductVariant` - варианты продуктов

**API Endpoints:**
```
GET  /api/v1/technologist/dashboard
GET  /api/v1/technologist/recipes/:id/versions
GET  /api/v1/technologist/recipes/:id/usage-tree
POST /api/v1/technologist/training-materials
GET  /api/v1/technologist/recipes/:id/training-materials
POST /api/v1/technologist/recipe-exams
GET  /api/v1/technologist/recipes/:id/exams
GET  /api/v1/technologist/staff/:id/recipe-exams
POST /api/v1/technologist/unified-create
POST /api/v1/technologist/activate-for-menu
GET  /api/v1/technologist/extras
POST /api/v1/technologist/extras/full
POST /api/v1/technologist/extras
PUT  /api/v1/technologist/extras/:id
DELETE /api/v1/technologist/extras/:id
GET  /api/v1/technologist/pizzas/:pizza_name/extras
POST /api/v1/technologist/pizzas/:pizza_name/extras
PUT  /api/v1/technologist/pizzas/:pizza_name/extras/:extra_id
DELETE /api/v1/technologist/pizzas/:pizza_name/extras/:extra_id
```

### Проблемы текущей реализации

1. **Смешанные ответственности:**
   - `RecipeService.UnifiedCreateMenuItem()` создает и Recipe, и NomenclatureItem
   - Технолог не должен создавать номенклатуру (это маркетолог)

2. **Tight Coupling:**
   - `TechnologistController` зависит от `RecipeService`
   - Прямые вызовы между сервисами

3. **Отсутствие событий:**
   - Нет доменных событий (`RecipeCreated`, `RecipeUpdated`)
   - Синхронные вызовы

4. **Нет версионирования:**
   - `RecipeVersion` есть в модели, но не используется полноценно

---

## 🎯 ЦЕЛИ МИГРАЦИИ

1. ✅ Выделить Recipe Domain в отдельный микросервис
2. ✅ Разделить ответственности: технолог создает только рецепты
3. ✅ Реализовать event-driven архитектуру
4. ✅ Добавить версионирование рецептов
5. ✅ Убрать tight coupling с другими сервисами
6. ✅ Подготовить к масштабированию (100+ филиалов)

---

## 📦 ЧТО ВЫНОСИМ

### ✅ Выносим в микросервис

**Сервисы:**
- `RecipeService` - CRUD рецептов
- `TechnologistService` - dashboard, аналитика
- `RecipeExplosionService` - расчет потребности

**Модели:**
- `Recipe`
- `RecipeIngredient`
- `RecipeNode`
- `RecipeVersion`
- `TrainingMaterial`
- `RecipeExam`
- `PizzaExtra`
- `ProductVariant`

**API:**
- Все endpoints из `/api/v1/technologist/*`

### ❌ НЕ выносим (остается в монолите)

**Модели:**
- `NomenclatureItem` - остается в nomenclature-service (будущий)
- `Stock` - остается в stock-service (будущий)
- `Branch` - общая модель

**Логика:**
- Создание `NomenclatureItem` - это не задача технолога
- Расчет себестоимости - через gRPC вызов stock-service
- Публикация в меню - через события Kafka

---

## 🏗️ АРХИТЕКТУРА МИКРОСЕРВИСА

### Структура проекта

```
technologist-service/
├── cmd/
│   └── server/
│       └── main.go
├── internal/
│   ├── api/
│   │   ├── recipe_handler.go
│   │   ├── technologist_handler.go
│   │   ├── training_handler.go
│   │   ├── extra_handler.go
│   │   └── routes.go
│   ├── services/
│   │   ├── recipe_service.go
│   │   ├── technologist_service.go
│   │   ├── recipe_explosion_service.go
│   │   └── versioning_service.go
│   ├── repositories/
│   │   ├── recipe_repository.go
│   │   ├── ingredient_repository.go
│   │   └── version_repository.go
│   ├── models/
│   │   ├── recipe.go
│   │   ├── ingredient.go
│   │   ├── version.go
│   │   └── ...
│   ├── clients/
│   │   ├── stock_client.go (gRPC)
│   │   └── nomenclature_client.go (gRPC, будущий)
│   ├── events/
│   │   ├── publisher.go
│   │   └── events.go
│   ├── config/
│   │   └── config.go
│   └── database/
│       └── postgres.go
├── proto/
│   └── recipe/
│       └── recipe.proto
├── Dockerfile
├── go.mod
├── go.sum
├── docker-compose.yml
└── README.md
```

### Технологический стек

- **Язык:** Go 1.24+
- **Фреймворк:** Gin (HTTP API)
- **ORM:** GORM
- **БД:** PostgreSQL (отдельная схема или БД)
- **gRPC:** для вызова stock-service
- **Kafka:** для публикации событий
- **Redis:** для кэширования (опционально)

---

## 🔌 API ENDPOINTS

### Recipe Management

```go
// Создание рецепта (БЕЗ создания номенклатуры!)
POST /api/v1/recipes
Request:
{
  "name": "Маргарита",
  "description": "Классическая пицца",
  "ingredients": [
    {
      "nomenclature_id": "uuid",
      "quantity": 200,
      "unit": "g"
    }
  ],
  "is_semi_finished": false,
  "portion_size": 1.0,
  "unit": "pcs"
}
Response:
{
  "recipe_id": "uuid",
  "name": "Маргарита",
  "created_at": "2025-01-XX"
}
Event: recipe.created

// Получение рецепта
GET /api/v1/recipes/:id
Response:
{
  "recipe_id": "uuid",
  "name": "Маргарита",
  "ingredients": [...],
  "current_version": 1
}

// Обновление рецепта
PUT /api/v1/recipes/:id
Request:
{
  "description": "Обновленное описание",
  "ingredients": [...]
}
Response:
{
  "recipe_id": "uuid",
  "version": 2
}
Event: recipe.updated

// Удаление рецепта
DELETE /api/v1/recipes/:id
Event: recipe.deleted
```

### Technologist Dashboard

```go
GET /api/v1/technologist/dashboard?branch_id=uuid
Response:
{
  "active_recipes_count": 45,
  "semi_finished_count": 12,
  "finished_goods_count": 33,
  "food_cost_variance": [...],
  "waste_loss_report": [...],
  "lms_readiness": {...},
  "recipe_integrity": {...},
  "critical_stock_alerts": [...]
}
```

### Recipe Versions

```go
GET /api/v1/recipes/:id/versions
Response:
{
  "recipe_id": "uuid",
  "versions": [
    {
      "version": 1,
      "created_at": "2025-01-XX",
      "created_by": "technologist-uuid",
      "change_reason": "Initial creation"
    }
  ]
}

// Откат к версии
POST /api/v1/recipes/:id/versions/:version/restore
Event: recipe.version_restored
```

### Training Materials

```go
POST /api/v1/training-materials
GET  /api/v1/recipes/:id/training-materials
```

### Recipe Exams

```go
POST /api/v1/recipe-exams
GET  /api/v1/recipes/:id/exams
GET  /api/v1/staff/:id/recipe-exams
```

### Extras Management

```go
GET    /api/v1/extras
POST   /api/v1/extras
PUT    /api/v1/extras/:id
DELETE /api/v1/extras/:id
GET    /api/v1/pizzas/:pizza_name/extras
POST   /api/v1/pizzas/:pizza_name/extras
```

---

## 📊 МОДЕЛИ ДАННЫХ

### Recipe (основная модель)

```go
type Recipe struct {
    ID              string    `gorm:"type:uuid;primary_key"`
    Name            string    `gorm:"not null"`
    Description     string
    IsSemiFinished  bool      `gorm:"default:false"`
    IsActive        bool      `gorm:"default:true"`
    PortionSize     float64
    Unit            string
    MenuItemID      *string   `gorm:"type:uuid"` // Связь с NomenclatureItem (read-only)
    StationIDs      []string  `gorm:"type:jsonb"`
    PhotoURLs       string    `gorm:"type:jsonb"`
    CurrentVersion  int       `gorm:"default:1"`
    CreatedAt       time.Time
    UpdatedAt       time.Time
    DeletedAt       gorm.DeletedAt
    
    // Relations
    Ingredients     []RecipeIngredient `gorm:"foreignKey:RecipeID"`
    Versions        []RecipeVersion    `gorm:"foreignKey:RecipeID"`
    Nodes           []RecipeNode      `gorm:"foreignKey:RecipeID"`
}
```

### RecipeIngredient

```go
type RecipeIngredient struct {
    ID                  string   `gorm:"type:uuid;primary_key"`
    RecipeID            string   `gorm:"type:uuid;not null"`
    NomenclatureID      *string  `gorm:"type:uuid"` // Сырье
    IngredientRecipeID  *string  `gorm:"type:uuid"` // Полуфабрикат (Recipe)
    NetQuantity        float64
    Unit               string
    IsOptional         bool     `gorm:"default:false"`
    VariantID          *string  `gorm:"type:uuid"`
    
    // Relations
    Recipe             Recipe   `gorm:"foreignKey:RecipeID"`
    Nomenclature       *NomenclatureItem `gorm:"foreignKey:NomenclatureID"` // Read-only через gRPC
}
```

### RecipeVersion

```go
type RecipeVersion struct {
    ID           string    `gorm:"type:uuid;primary_key"`
    RecipeID     string    `gorm:"type:uuid;not null"`
    Version      int       `gorm:"not null"`
    RecipeData   string    `gorm:"type:jsonb"` // Snapshot рецепта
    ChangeReason string
    CreatedBy    string    `gorm:"type:uuid"`
    CreatedAt    time.Time
    
    Recipe       Recipe    `gorm:"foreignKey:RecipeID"`
}
```

---

## 🔗 ЗАВИСИМОСТИ

### Внешние сервисы (gRPC)

**Stock Service:**
- `CalculatePrimeCost(recipeID, branchID)` - расчет себестоимости
- Используется для dashboard (Food Cost Variance)

**Nomenclature Service (будущий):**
- `GetNomenclatureItem(id)` - получение данных номенклатуры
- Используется для валидации ингредиентов

### Kafka Topics

**Публикуем:**
- `recipe.created` - рецепт создан
- `recipe.updated` - рецепт обновлен
- `recipe.deleted` - рецепт удален
- `recipe.version_created` - создана новая версия
- `recipe.version_restored` - откат к версии

**Подписываемся:**
- `nomenclature.updated` - обновление номенклатуры (для валидации)
- `stock.updated` - обновление остатков (для dashboard)

### База данных

**Вариант 1: Отдельная БД**
- Полная изоляция
- Сложнее JOIN'ы с другими данными

**Вариант 2: Отдельная схема в той же БД**
- Проще миграция
- Можно делать JOIN'ы через dblink (PostgreSQL)

**Рекомендация:** Начать с отдельной схемы, потом мигрировать в отдельную БД.

---

## 📨 СОБЫТИЯ KAFKA

### recipe.created

```json
{
  "event_type": "recipe.created",
  "event_id": "uuid",
  "aggregate_id": "recipe-uuid",
  "aggregate_version": 1,
  "timestamp": "2025-01-XXT10:00:00Z",
  "payload": {
    "recipe_id": "uuid",
    "name": "Маргарита",
    "description": "Классическая пицца",
    "is_semi_finished": false,
    "ingredients": [
      {
        "nomenclature_id": "uuid",
        "quantity": 200,
        "unit": "g"
      }
    ],
    "created_by": "technologist-uuid",
    "branch_id": "uuid"
  }
}
```

### recipe.updated

```json
{
  "event_type": "recipe.updated",
  "event_id": "uuid",
  "aggregate_id": "recipe-uuid",
  "aggregate_version": 2,
  "timestamp": "2025-01-XXT11:00:00Z",
  "payload": {
    "recipe_id": "uuid",
    "version": 2,
    "changes": {
      "description": "Обновленное описание",
      "ingredients": [...]
    },
    "updated_by": "technologist-uuid",
    "change_reason": "Исправление рецептуры"
  }
}
```

### recipe.deleted

```json
{
  "event_type": "recipe.deleted",
  "event_id": "uuid",
  "aggregate_id": "recipe-uuid",
  "aggregate_version": 3,
  "timestamp": "2025-01-XXT12:00:00Z",
  "payload": {
    "recipe_id": "uuid",
    "deleted_by": "technologist-uuid",
    "reason": "Устаревший рецепт"
  }
}
```

---

## 📅 ПЛАН МИГРАЦИИ ПО ШАГАМ

### Этап 1: Подготовка инфраструктуры (Неделя 1) ✅ В ПРОЦЕССЕ

**Задачи:**
- [x] Создать структуру проекта `technologist-service`
- [x] Настроить `go.mod`, `Dockerfile`, `docker-compose.yml`
- [x] Настроить подключение к PostgreSQL (`internal/database/postgres.go`)
- [x] Настроить Kafka producer для событий (`internal/events/publisher.go`)
- [x] Создать proto файлы для gRPC (`proto/recipe/recipe.proto`)
- [x] Создать `main.go` с базовой структурой
- [x] Создать конфигурацию (`internal/config/config.go`)
- [x] Создать структуры событий (`internal/events/events.go`)

**Результат:**
- ✅ Проект создан, компилируется
- ✅ Структура директорий готова
- ✅ Kafka producer настроен
- ✅ Proto файлы созданы
- ⏳ Подключение к БД (нужно протестировать)
- ⏳ Kafka producer (нужно протестировать)

---

### Этап 2: Миграция моделей (Неделя 1-2) ✅ ЗАВЕРШЕН

**Задачи:**
- [x] Скопировать модели: `Recipe`, `RecipeIngredient`, `RecipeVersion`, etc.
- [x] Адаптировать модели под микросервис (убрать зависимости от NomenclatureItem)
- [x] Настроить Atlas для управления миграциями БД
- [x] Установить Atlas CLI
- [x] Добавить зависимости (atlas-provider-gorm)
- [ ] Создать первую миграцию через Atlas (будет при запуске сервиса)
- [ ] Написать репозитории для моделей (следующий этап)

**Результат:**
- ✅ Модели готовы (9 файлов в `internal/models/`)
- ✅ Atlas настроен (`atlas.hcl`, скрипты, документация)
- ✅ Atlas CLI установлен (`atlas.exe`)
- ✅ Зависимости добавлены
- ⏳ Миграции (будут сгенерированы при первом запуске)
- ⏳ Репозитории (Этап 3)

---

### Этап 3: Миграция RecipeService (Неделя 2-3) ✅ В ПРОЦЕССЕ

**Задачи:**
- [x] Создать репозитории (RecipeRepository, IngredientRepository, VersionRepository)
- [x] Скопировать `RecipeService` из монолита
- [x] Убрать создание `NomenclatureItem` (это не задача технолога!)
- [x] Убрать прямое обновление `NomenclatureItem.LastPrice`
- [x] Добавить публикацию событий (`recipe.created`, `recipe.updated`, `recipe.deleted`)
- [x] Реализовать версионирование рецептов (CreateVersion, RestoreVersion)
- [ ] Добавить остальные методы (GetRecipes, GetRecipe уже есть)
- [ ] Написать unit-тесты

**Изменения в логике:**

**БЫЛО (неправильно):**
```go
func UnifiedCreateMenuItem() {
    // Создает NomenclatureItem - НЕПРАВИЛЬНО!
    tx.Create(nomenclatureData)
    // Создает Recipe
    tx.Create(recipe)
}
```

**СТАЛО (правильно):**
```go
func CreateRecipe() {
    // Создает ТОЛЬКО Recipe
    tx.Create(recipe)
    // Публикует событие
    publisher.Publish("recipe.created", event)
}
```

**Результат:**
- `RecipeService` работает независимо
- События публикуются
- Версионирование работает

---

### Этап 4: Миграция TechnologistService (Неделя 3)

**Задачи:**
- [x] Скопировать `TechnologistService` (dashboard, аналитика)
- [x] Адаптировать под микросервис
- [x] Создать `StockClient` (gRPC клиент с моками)
- [x] Реализовать `GetProductionDashboard()` с методами:
  - [x] `getFoodCostVariance()` - через StockService gRPC (моки)
  - [x] `getWasteLossReport()` - через StockService gRPC (моки)
  - [x] `getCriticalStockAlerts()` - через StockService gRPC (моки)
  - [x] `getRecipeIntegrity()` - локальная проверка рецептов
  - [x] `getActionRequired()` - товары, требующие внимания
- [ ] Реализовать реальные gRPC вызовы когда StockService будет готов
- [ ] Написать unit-тесты

**Результат:**
- Dashboard работает (с моками StockService)
- Аналитика работает
- gRPC клиент настроен (моки)

---

### Этап 5: Миграция API (Неделя 3-4)

**Задачи:**
- [x] Создать handlers для всех endpoints
- [x] Настроить роутинг (Gin)
- [x] Реализовать CRUD для рецептов:
  - [x] GET /api/v1/recipes (список)
  - [x] GET /api/v1/recipes/:id
  - [x] POST /api/v1/recipes
  - [x] PUT /api/v1/recipes/:id
  - [x] DELETE /api/v1/recipes/:id
- [x] Реализовать версионирование:
  - [x] GET /api/v1/recipes/:id/versions
  - [x] POST /api/v1/recipes/:id/versions/:version/restore
- [x] Реализовать CRUD для узлов (recipe-nodes):
  - [x] GET /api/v1/recipe-nodes
  - [x] POST /api/v1/recipe-nodes
  - [x] PUT /api/v1/recipe-nodes/:id
  - [x] DELETE /api/v1/recipe-nodes/:id
- [ ] Добавить middleware (auth, logging)
- [ ] Написать integration-тесты

**Результат:**
- ✅ Все основные API endpoints работают
- ✅ Роутинг настроен
- ⏳ Middleware в разработке
- ⏳ Тесты в разработке

---

### Этап 6: Интеграция с монолитом (Неделя 4)

**Задачи:**
- [ ] Обновить монолит для использования gRPC клиента
- [ ] Настроить fallback (если микросервис недоступен)
- [ ] Настроить circuit breaker
- [ ] Написать e2e тесты

**Результат:**
- Монолит использует микросервис
- Fallback работает
- E2E тесты проходят

---

### Этап 7: Миграция данных (Неделя 4-5)

**Задачи:**
- [ ] Написать скрипт миграции данных из монолита
- [ ] Протестировать миграцию на staging
- [ ] Выполнить миграцию на production
- [ ] Проверить целостность данных

**Результат:**
- Данные мигрированы
- Целостность проверена

---

### Этап 8: Мониторинг и оптимизация (Неделя 5)

**Задачи:**
- [ ] Настроить Prometheus метрики
- [ ] Настроить distributed tracing (Jaeger)
- [ ] Настроить логирование (структурированные логи)
- [ ] Оптимизировать запросы к БД

**Результат:**
- Мониторинг работает
- Трассировка работает
- Производительность оптимизирована

---

## 🧪 ТЕСТИРОВАНИЕ

### Unit Tests

**Что тестируем:**
- `RecipeService.CreateRecipe()` - создание рецепта
- `RecipeService.UpdateRecipe()` - обновление рецепта
- `RecipeService.DeleteRecipe()` - удаление рецепта
- `VersioningService.CreateVersion()` - создание версии
- `TechnologistService.GetProductionDashboard()` - dashboard

**Покрытие:** >80%

### Integration Tests

**Что тестируем:**
- API endpoints (через HTTP)
- gRPC клиенты (моки)
- Kafka producer (моки)
- БД операции

### E2E Tests

**Что тестируем:**
- Полный flow: создание рецепта → событие → обновление меню
- Интеграция с монолитом
- Fallback при недоступности сервиса

---

## ⚠️ РИСКИ И МИТИГАЦИЯ

### Риск 1: Потеря данных при миграции

**Митигация:**
- Полный backup БД перед миграцией
- Миграция в несколько этапов (сначала read-only)
- Rollback план

### Риск 2: Недоступность микросервиса

**Митигация:**
- Circuit breaker в монолите
- Fallback на старую логику (временно)
- Health checks и алерты

### Риск 3: Рассинхронизация данных

**Митигация:**
- Event-driven обновление
- Idempotent handlers
- Retry mechanism

### Риск 4: Производительность

**Митигация:**
- Кэширование часто используемых данных
- Оптимизация запросов к БД
- Load testing перед production

---

## 📊 МЕТРИКИ УСПЕХА

- ✅ Все API endpoints работают
- ✅ События публикуются в Kafka
- ✅ Версионирование работает
- ✅ Тесты проходят (>80% покрытие)
- ✅ Производительность: <100ms для большинства запросов
- ✅ Доступность: >99.9%

---

## 📝 ЧЕКЛИСТ МИГРАЦИИ

### Подготовка
- [ ] Структура проекта создана
- [ ] Инфраструктура настроена (БД, Kafka)
- [ ] Модели мигрированы

### Разработка
- [ ] RecipeService мигрирован
- [ ] TechnologistService мигрирован
- [ ] API endpoints работают
- [ ] События публикуются
- [ ] Версионирование работает

### Тестирование
- [ ] Unit tests написаны и проходят
- [ ] Integration tests написаны и проходят
- [ ] E2E tests написаны и проходят

### Интеграция
- [ ] Монолит обновлен для использования gRPC
- [ ] Fallback настроен
- [ ] Мониторинг настроен

### Production
- [ ] Данные мигрированы
- [ ] Мониторинг работает
- [ ] Документация обновлена

---

## 🔄 ОБНОВЛЕНИЕ ДОКУМЕНТА

**После каждого этапа:**
- [ ] Обновить статус задач
- [ ] Добавить заметки о проблемах
- [ ] Обновить метрики
- [ ] Добавить lessons learned

---

**Последнее обновление:** 2025-01-XX  
**Версия:** 1.0

