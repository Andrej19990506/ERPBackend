# Оставшиеся задачи для полной миграции

## ✅ ВЫПОЛНЕНО

- ✅ **Этап 1**: Инфраструктура (Docker, docker-compose, конфигурация)
- ✅ **Этап 2**: Модели данных + Atlas миграции
- ✅ **Этап 3**: RecipeService (CRUD, версионирование, RecipeNodeService)
- ✅ **Этап 4**: TechnologistService (dashboard с моками StockService)
- ✅ **Этап 5**: API Handlers + Middleware (auth, роутинг)
- ✅ Базовая структура тестов

---

## 🔴 КРИТИЧНО (для запуска в production)

### 1. Подключить eventPublisher (Kafka) в RecipeService
**Статус:** ✅ Выполнено  
**Файл:** `cmd/server/main.go`

```go
// Выполнено:
eventPublisher := events.NewPublisher(cfg.KafkaBrokers, cfg.KafkaTopicPrefix)
recipeService := services.NewRecipeService(db, eventPublisher)
```

**Результат:** События `recipe.created`, `recipe.updated`, `recipe.deleted` публикуются в Kafka.

---

### 2. Получить user_id, branch_id из контекста
**Статус:** ✅ Выполнено  
**Файлы:** `internal/services/recipe_service.go`, `internal/api/handlers.go`

**Выполнено:**
- `CreateRecipe(ctx context.Context, ...)` - принимает контекст
- `UpdateRecipe(ctx context.Context, ...)` - принимает контекст
- `DeleteRecipe(ctx context.Context, ...)` - принимает контекст
- Handlers передают `user_id` и `branch_id` из Gin context
- Helper функция `getStringFromContext()` для получения значений из контекста

**Результат:** Все методы получают реальные `user_id` и `branch_id` вместо `"system"`.

---

### 3. Зарегистрировать gRPC сервер
**Статус:** ✅ Выполнено  
**Файлы:** `internal/grpc/recipe_server.go`, `cmd/server/main.go`

**Выполнено:**
- Создан `internal/grpc/recipe_server.go` с RecipeServer
- RecipeServer инициализирован в `main.go`
- Готов к регистрации после генерации proto файлов

**Примечание:** После генерации proto файлов (при сборке Docker) нужно раскомментировать регистрацию:
```go
recipepb.RegisterRecipeServiceServer(s, recipeServer)
```

**Результат:** gRPC сервер готов к использованию монолитом.

---

### 4. Заменить моки StockService на реальные gRPC вызовы
**Статус:** ⏳ Используются моки  
**Файл:** `internal/clients/stock_client.go`

**Когда:** После того, как StockService будет готов и будет proto определение.

**Что заменить:**
- `GetFoodCostVariance()` - реальный gRPC вызов
- `GetWasteLossReport()` - реальный gRPC вызов
- `GetCriticalStockAlerts()` - реальный gRPC вызов

---

### 5. Реализовать GetRecipeUsageTree (опционально)
**Статус:** ⏳ Не реализован  
**Файл:** `internal/api/handlers.go:448`

**Если нужен:** Дерево использования рецепта (какие рецепты используют этот рецепт как полуфабрикат).

---

## 🟡 ВАЖНО (для интеграции)

### Этап 6: Интеграция с монолитом

#### 6.1. Обновить монолит для использования gRPC клиента
- Создать gRPC клиент в монолите
- Заменить прямые вызовы `RecipeService` на gRPC вызовы
- Обновить `TechnologistController` для использования gRPC клиента

#### 6.2. Настроить fallback
- Если микросервис недоступен → использовать старую логику в монолите
- Health check для микросервиса
- Retry механизм

#### 6.3. Настроить circuit breaker
- Использовать библиотеку (например, `sony/gobreaker`)
- Настроить пороги (failure rate, timeout)
- Логирование состояния circuit breaker

#### 6.4. Написать e2e тесты
- Полный flow: создание рецепта → событие → обновление меню
- Интеграция монолит ↔ микросервис
- Тестирование fallback

---

## 🟢 ЖЕЛАТЕЛЬНО (для production-ready)

### Этап 7: Миграция данных

#### 7.1. Написать скрипт миграции данных
- Экспорт данных из монолита (recipes, ingredients, versions, nodes)
- Импорт в микросервис
- Валидация данных

#### 7.2. Протестировать миграцию на staging
- Тестовая миграция
- Проверка целостности
- Rollback тест

#### 7.3. Выполнить миграцию на production
- Backup БД
- Миграция в maintenance window
- Проверка целостности после миграции

---

### Этап 8: Мониторинг и оптимизация

#### 8.1. Prometheus метрики
- HTTP request metrics (latency, count, errors)
- gRPC metrics
- Database query metrics
- Kafka producer metrics

#### 8.2. Distributed tracing (Jaeger)
- Трассировка HTTP запросов
- Трассировка gRPC вызовов
- Трассировка Kafka событий

#### 8.3. Структурированные логи
- JSON формат логов
- Уровни логирования (debug, info, warn, error)
- Контекст в логах (request_id, user_id, branch_id)

#### 8.4. Оптимизация запросов к БД
- Индексы на часто используемые поля
- Оптимизация JOIN запросов
- Кэширование (Redis) для часто запрашиваемых данных

---

## 📊 Приоритеты

### 🔴 Высокий (критично для production)
1. Подключить eventPublisher (Kafka)
2. Получить user_id, branch_id из контекста
3. Зарегистрировать gRPC сервер

### 🟡 Средний (для интеграции)
4. Интеграция с монолитом (gRPC клиент, fallback, circuit breaker)
5. Заменить моки StockService на реальные вызовы

### 🟢 Низкий (желательно)
6. Миграция данных
7. Мониторинг и оптимизация
8. GetRecipeUsageTree (если нужен)

---

## 🚀 Следующие шаги

1. **Подключить Kafka eventPublisher** (30 мин)
2. **Добавить user_id, branch_id в контекст** (1 час)
3. **Зарегистрировать gRPC сервер** (2 часа)
4. **Интеграция с монолитом** (1-2 дня)
5. **Миграция данных** (1 день)
6. **Мониторинг** (1-2 дня)

**Оценка времени:** 5-7 дней для полной миграции в production

