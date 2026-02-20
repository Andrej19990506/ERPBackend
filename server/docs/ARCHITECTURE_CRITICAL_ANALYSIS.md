# 🔥 КРИТИЧЕСКИЙ АРХИТЕКТУРНЫЙ АНАЛИЗ МОНОЛИТА
## Анализ от Senior Backend Architect (Food-Tech, 10+ лет опыта)

**Дата анализа:** 2025-01-XX  
**Версия системы:** Монолит (Go + GORM + Redis + Kafka)  
**Цель:** Выявление критических проблем перед масштабированием до федерального уровня

---

## 📋 EXECUTIVE SUMMARY

**Текущее состояние:** Функциональный монолит с признаками "Big Ball of Mud"  
**Критичность:** 🔴 **ВЫСОКАЯ** — система не готова к масштабированию  
**Рекомендация:** Поэтапный рефакторинг с выделением bounded contexts в микросервисы

---

## 1️⃣ ЧТО ПРОИСХОДИТ ШАГ ЗА ШАГОМ (текущая логика)

### Сценарий: Создание рецепта и публикация в меню

```
┌─────────────────────────────────────────────────────────────┐
│ ШАГ 1: Технолог создает рецепт                              │
│ POST /api/v1/technologist/unified-create                    │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ RecipeService.UnifiedCreateMenuItem()                       │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Начинает транзакцию (tx.Begin())                     │ │
│ │ 2. Создает NomenclatureItem:                            │ │
│ │    - IsSaleable = true (для finished)                   │ │
│ │    - IsSaleable = false (для semi-finished)             │ │
│ │    - Генерирует SKU из имени (!!!)                      │ │
│ │ 3. Создает Recipe:                                      │ │
│ │    - MenuItemID = &nomenclatureData.ID                  │ │
│ │    - IsSemiFinished = false/true                        │ │
│ │    - Сохраняет ингредиенты отдельно                     │ │
│ │ 4. Создает PizzaRecipe (legacy, для обратной совместим.)│ │
│ │ 5. Коммитит транзакцию (tx.Commit())                    │ │
│ │ 6. invalidateMenuCache() - инвалидирует Redis кэш       │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ ШАГ 2: Автоматический расчет себестоимости                  │
│ RecipeService.SetNomenclatureCostFromRecipe()              │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Получает первый филиал (!!!)                         │ │
│ │ 2. Вызывает StockService.CalculatePrimeCost()           │ │
│ │ 3. Обновляет NomenclatureItem.LastPrice = себестоимость │ │
│ │    (ПРЯМОЕ обновление БД, минуя сервисный слой)         │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ ШАГ 3: Маркетолог публикует в меню                         │
│ PUT /api/v1/inventory/nomenclature/:id                      │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ NomenclatureService.UpdateItem()                            │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Обновляет ImageURL, Description, LastPrice (с наценкой)│ │
│ │ 2. Устанавливает IsSaleable = true                      │ │
│ │ 3. Автоматически IsReadyForSale = true (если IsSaleable)│ │
│ │ 4. Обновляет БД через GORM Updates()                    │ │
│ │ 5. Явно обновляет флаги через Select()                  │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ NomenclatureController.UpdateNomenclatureItem()             │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Вызывает MenuService.ForceReload()                  │ │
│ │    (СИНХРОННЫЙ вызов, блокирует HTTP response)         │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ ШАГ 4: Загрузка меню для клиента                            │
│ MenuService.LoadMenu()                                      │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Загружает все Recipe (IsSemiFinished=false)          │ │
│ │    с Preload("Ingredients") - N+1 query оптимизация    │ │
│ │ 2. Загружает все ProductVariant                         │ │
│ │ 3. Фильтрует по IsSaleable=true AND IsReadyForSale=true│ │
│ │ 4. JOIN с PizzaRecipe (legacy)                          │ │
│ │ 5. JOIN с NomenclatureItem (для ImageURL, Price)        │ │
│ │ 6. Создает in-memory мапы (pizzasMap, extrasMap)        │ │
│ │ 7. Атомарно заменяет старые мапы (потокобезопасно)     │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
```

### 🔴 КРИТИЧЕСКИЕ ПРОБЛЕМЫ В ТЕКУЩЕМ FLOW:

1. **Смешанные ответственности:**
   - `RecipeService` создает `NomenclatureItem` (должен быть в `NomenclatureService`)
   - `RecipeService` напрямую обновляет `NomenclatureItem.LastPrice` (нарушение инкапсуляции)
   - `NomenclatureController` вызывает `MenuService.ForceReload()` (tight coupling)

2. **Отсутствие событийной модели:**
   - Нет доменных событий (`RecipeCreated`, `NomenclatureUpdated`, `MenuPublished`)
   - Синхронные вызовы между сервисами
   - Нет eventual consistency

3. **Проблемы с транзакциями:**
   - Одна транзакция на весь flow (долгий lock)
   - Нет saga pattern для распределенных операций
   - При падении на шаге 3 - откат всего (включая шаг 1)

4. **Кэширование:**
   - In-memory кэш в `MenuService` (не масштабируется)
   - Инвалидация через Redis pub/sub (но нет подписчиков)
   - Нет TTL, нет стратегии обновления

---

## 2️⃣ СМЕШАННЫЕ ДОМЕНЫ/ОТВЕТСТВЕННОСТИ

### 🟡 RecipeService (1118 строк) - GOD OBJECT

**Что делает:**
- ✅ Создание/обновление рецептов
- ❌ Создание номенклатуры (`UnifiedCreateMenuItem`)
- ❌ Расчет себестоимости (`SetNomenclatureCostFromRecipe`)
- ❌ Обновление цены номенклатуры (прямой SQL)
- ❌ Управление кэшем меню (`invalidateMenuCache`)
- ❌ Валидация ингредиентов
- ❌ Управление RecipeNode (дерево рецептов)
- ❌ Поиск orphaned ingredients

**Должно быть:**
- `RecipeService` - только CRUD рецептов
- `RecipeValidationService` - валидация ингредиентов, циклов
- `RecipeTreeService` - управление деревом рецептов
- `CostCalculationService` - расчет себестоимости
- `NomenclatureService` - создание/обновление номенклатуры

### 🟡 NomenclatureService (1714 строк) - GOD OBJECT

**Что делает:**
- ✅ CRUD номенклатуры
- ❌ Импорт из Excel/CSV (500+ строк)
- ❌ Валидация единиц измерения
- ❌ Генерация SKU
- ❌ Нормализация UoM (дублирование с ProcurementService)
- ❌ Расчет conversion_factor
- ❌ Валидация PLU кодов
- ❌ Автоматическое создание категорий

**Должно быть:**
- `NomenclatureService` - только CRUD
- `NomenclatureImportService` - импорт данных
- `SKUGenerationService` - генерация SKU
- `UoMNormalizationService` - нормализация единиц (общий сервис)
- `CategoryService` - управление категориями

### 🔴 StockService (2035 строк) - МЕГА GOD OBJECT

**Что делает:**
- ✅ Управление остатками
- ✅ Расчет себестоимости (WAC, FIFO)
- ✅ Инвентаризация
- ✅ Batch import
- ❌ Валидация единиц измерения (дублирование)
- ❌ Расчет потребности в ингредиентах
- ❌ Прогнозирование спроса
- ❌ Управление партиями

**Должно быть:**
- `StockService` - только остатки
- `CostCalculationService` - себестоимость (WAC, FIFO)
- `InventoryService` - инвентаризация
- `BatchManagementService` - управление партиями
- `DemandForecastService` - прогнозирование

### 🟡 MenuService (512 строк)

**Что делает:**
- ✅ Загрузка меню из БД
- ✅ In-memory кэш
- ❌ JOIN логика (должна быть в репозитории)
- ❌ Фильтрация по флагам (должна быть в query)
- ❌ Трансформация данных (должна быть в mapper)

**Должно быть:**
- `MenuService` - бизнес-логика меню
- `MenuRepository` - загрузка из БД
- `MenuCacheService` - кэширование (Redis)
- `MenuMapper` - трансформация данных

---

## 3️⃣ СООТВЕТСТВИЕ BEST PRACTICES 2025-2026

### ❌ Bounded Contexts - НЕ СОБЛЮДЕНО

**Проблема:** Все домены в одной БД, общие модели, нет четких границ.

**Должно быть:**
```
┌─────────────────────────────────────────────────────────┐
│ Recipe Context                                           │
│ - Recipe, RecipeIngredient, RecipeNode                  │
│ - Собственная БД или schema                             │
└─────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────┐
│ Nomenclature Context                                     │
│ - NomenclatureItem, Category                            │
│ - Собственная БД или schema                             │
└─────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────┐
│ Menu Context                                             │
│ - MenuItem (read model), MenuVersion                   │
│ - Собственная БД или schema                             │
└─────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────┐
│ Stock Context                                            │
│ - Stock, Batch, Inventory                               │
│ - Собственная БД или schema                             │
└─────────────────────────────────────────────────────────┘
```

### ❌ Single Responsibility - НАРУШЕНО

**Примеры:**
- `RecipeService.UnifiedCreateMenuItem()` - создает и Recipe, и NomenclatureItem
- `NomenclatureService.UpdateItem()` - обновляет данные И вызывает `MenuService.ForceReload()`
- `StockService.CalculatePrimeCost()` - использует данные из Recipe, Nomenclature, Stock

### ❌ CQRS - НЕ РЕАЛИЗОВАНО

**Проблема:** Одна модель для чтения и записи.

**Должно быть:**
```
Write Side:
- RecipeAggregate (с ингредиентами)
- NomenclatureAggregate
- MenuPublicationCommand

Read Side:
- MenuView (оптимизированная для клиентов)
- RecipeView (для технолога)
- NomenclatureView (для закупщика)
```

### ❌ Event-Driven - ЧАСТИЧНО

**Текущее состояние:**
- Redis pub/sub для инвалидации кэша (`menu:update`)
- Нет доменных событий
- Нет event sourcing
- Нет event store

**Должно быть:**
- Kafka topics для доменных событий
- Event handlers для обновления read models
- Saga pattern для распределенных транзакций

### ❌ Eventual Consistency - НЕ РЕАЛИЗОВАНО

**Проблема:** Все синхронно, одна транзакция.

**Должно быть:**
```
RecipeCreated → Kafka → MenuService обновляет read model (async)
NomenclatureUpdated → Kafka → MenuService обновляет read model (async)
MenuPublished → Kafka → Cache invalidation (async)
```

---

## 4️⃣ ПРОБЛЕМЫ ПРИ РОСТЕ ДО ФЕДЕРАЛЬНОГО УРОВНЯ

### 🔴 Проблема #1: Единая БД для всех филиалов

**Текущее состояние:**
- Одна PostgreSQL для всех филиалов
- Нет партиционирования по филиалам
- Нет изоляции данных

**Что сломается:**
- При 100+ точках: deadlocks, медленные запросы
- Невозможность регионального масштабирования
- Нет возможности дать доступ только к своему филиалу

**Решение:**
- Multi-tenant архитектура (tenant_id в каждой таблице)
- Или отдельные БД на регион
- Или sharding по филиалам

### 🔴 Проблема #2: In-memory кэш не масштабируется

**Текущее состояние:**
- `MenuService` хранит меню в памяти процесса
- При масштабировании (несколько инстансов) - разные версии меню

**Что сломается:**
- Клиент видит разные цены в зависимости от инстанса
- Нет синхронизации между инстансами
- При рестарте - холодный старт (медленная загрузка)

**Решение:**
- Redis как distributed cache
- Event-driven обновление кэша
- TTL и стратегия обновления

### 🔴 Проблема #3: Региональные цены

**Текущее состояние:**
- `NomenclatureItem.LastPrice` - одно значение для всех
- Нет привязки к филиалу/региону

**Что сломается:**
- Невозможность установить разные цены в Москве и регионах
- Невозможность разных цен для франчайзи
- Невозможность акций только в определенных филиалах

**Решение:**
- `PriceService` с поддержкой multi-tenant pricing
- Таблица `nomenclature_prices` (nomenclature_id, branch_id, price, valid_from, valid_to)
- Event `PriceUpdated` → обновление меню

### 🔴 Проблема #4: Частые обновления меню

**Текущее состояние:**
- `LoadMenu()` - тяжелый запрос с JOIN'ами
- Вызывается синхронно при каждом обновлении
- Блокирует HTTP response

**Что сломается:**
- При 10+ обновлениях в минуту - очередь запросов
- Timeout'ы при загрузке меню
- Падение производительности

**Решение:**
- Event-driven обновление read model
- Версионирование меню (MenuVersion)
- Lazy loading и incremental updates

### 🔴 Проблема #5: Дублирование логики UoM

**Текущее состояние:**
- `NomenclatureService` нормализует единицы
- `ProcurementService` нормализует единицы
- Разная логика, разные баги

**Что сломается:**
- Рассинхронизация данных
- Разные результаты в разных местах
- Сложность поддержки

**Решение:**
- Общий `UoMNormalizationService`
- Единая логика конвертации
- Тесты на всех сценариях

---

## 5️⃣ АРХИТЕКТУРНЫЕ НАРУШЕНИЯ

### 🔴 God Objects

1. **StockService (2035 строк)**
   - Управление остатками
   - Расчет себестоимости
   - Инвентаризация
   - Batch import
   - Валидация

2. **NomenclatureService (1714 строк)**
   - CRUD
   - Импорт
   - Валидация
   - Генерация SKU
   - Нормализация UoM

3. **RecipeService (1118 строк)**
   - CRUD рецептов
   - Создание номенклатуры
   - Расчет себестоимости
   - Управление деревом

### 🔴 Tight Coupling

1. **RecipeService → NomenclatureService**
   ```go
   // RecipeService напрямую создает NomenclatureItem
   tx.Create(nomenclatureData)
   ```

2. **NomenclatureController → MenuService**
   ```go
   // Синхронный вызов при обновлении
   nc.menuService.ForceReload()
   ```

3. **RecipeService → StockService**
   ```go
   // Прямой вызов для расчета себестоимости
   s.stockService.CalculatePrimeCost(recipeID, branch.ID, nil)
   ```

### 🔴 Дублирование логики

1. **Нормализация UoM:**
   - `NomenclatureService.validateAndFixUnitSettings()`
   - `ProcurementCatalogService.calculateConversionFactorFromUnits()`
   - Разная логика, разные баги

2. **Генерация SKU:**
   - `RecipeService.UnifiedCreateMenuItem()` - `strings.ToUpper(strings.ReplaceAll(name, " ", "_"))`
   - `NomenclatureService.CreateItem()` - другая логика
   - Нет единого места

3. **Валидация ингредиентов:**
   - В `RecipeService`
   - В `OrderService` (при создании заказа)
   - Разная логика

### 🔴 Нарушение инкапсуляции

1. **Прямое обновление БД:**
   ```go
   // RecipeService напрямую обновляет NomenclatureItem
   s.db.Model(&models.NomenclatureItem{}).Where("id = ?", nomenclatureID).Update("last_price", costRounded)
   ```

2. **Прямой доступ к БД из контроллера:**
   - Контроллеры знают о GORM
   - Нет слоя репозиториев

### 🔴 Отсутствие слоев

**Текущая структура:**
```
Controller → Service → DB (GORM)
```

**Должна быть:**
```
Controller → Application Service → Domain Service → Repository → DB
         → Event Publisher
         → Cache Service
```

---

## 6️⃣ ROADMAP: ВЫНОС В МИКРОСЕРВИСЫ (3-6 месяцев)

### 📅 Фаза 1: Подготовка (Месяц 1)

**Цель:** Подготовить инфраструктуру для микросервисов

**Задачи:**
1. ✅ Настроить Kafka для доменных событий
2. ✅ Настроить Redis как distributed cache
3. ✅ Добавить event publisher в текущий монолит
4. ✅ Создать общий `UoMNormalizationService`
5. ✅ Вынести общую логику в shared libraries

**Результат:**
- Инфраструктура готова
- События публикуются (но еще не обрабатываются)
- Общая логика не дублируется

### 📅 Фаза 2: Recipe Service (Месяц 2)

**Цель:** Выделить Recipe в отдельный сервис

**Задачи:**
1. Создать `recipe-service` (Go)
2. Вынести `Recipe`, `RecipeIngredient`, `RecipeNode`
3. Настроить gRPC API
4. Создать события: `RecipeCreated`, `RecipeUpdated`, `RecipeDeleted`
5. Обновить монолит для использования gRPC

**События Kafka:**
```json
{
  "event_type": "recipe.created",
  "recipe_id": "uuid",
  "name": "Маргарита",
  "is_semi_finished": false,
  "menu_item_id": "uuid",
  "timestamp": "2025-01-XX"
}
```

**Результат:**
- Recipe управляется отдельным сервисом
- Монолит подписывается на события
- Обратная совместимость сохранена

### 📅 Фаза 3: Nomenclature Service (Месяц 3)

**Цель:** Выделить Nomenclature в отдельный сервис

**Задачи:**
1. Создать `nomenclature-service` (Go)
2. Вынести `NomenclatureItem`, `Category`
3. Настроить gRPC API
4. Создать события: `NomenclatureCreated`, `NomenclatureUpdated`, `NomenclaturePriceUpdated`
5. Обновить монолит для использования gRPC

**События Kafka:**
```json
{
  "event_type": "nomenclature.updated",
  "nomenclature_id": "uuid",
  "name": "Маргарита",
  "last_price": 450.00,
  "is_saleable": true,
  "is_ready_for_sale": true,
  "image_url": "https://...",
  "timestamp": "2025-01-XX"
}
```

**Результат:**
- Nomenclature управляется отдельным сервисом
- Recipe Service подписывается на события
- Menu Service подписывается на события

### 📅 Фаза 4: Menu Service (Месяц 4)

**Цель:** Выделить Menu в отдельный сервис с CQRS

**Задачи:**
1. Создать `menu-service` (Go)
2. Реализовать CQRS:
   - Write: `MenuPublicationCommand`, `MenuVersion`
   - Read: `MenuView` (оптимизированная для клиентов)
3. Подписаться на события:
   - `recipe.created` → обновить read model
   - `nomenclature.updated` → обновить read model
4. Настроить Redis cache с TTL
5. Создать события: `MenuPublished`, `MenuVersionCreated`

**События Kafka:**
```json
{
  "event_type": "menu.published",
  "menu_version": "v1.2.3",
  "branch_id": "uuid",
  "published_at": "2025-01-XX",
  "items_count": 45
}
```

**Результат:**
- Menu - отдельный сервис
- Event-driven обновление
- Быстрая загрузка для клиентов

### 📅 Фаза 5: Stock Service (Месяц 5)

**Цель:** Выделить Stock в отдельный сервис

**Задачи:**
1. Создать `stock-service` (Go)
2. Вынести `Stock`, `Batch`, `Inventory`
3. Разделить на подсервисы:
   - `stock-management-service` - остатки
   - `cost-calculation-service` - себестоимость
4. Настроить gRPC API
5. Создать события: `StockUpdated`, `CostCalculated`

**Результат:**
- Stock - отдельный сервис
- Recipe Service использует gRPC для расчета себестоимости
- Event-driven обновление остатков

### 📅 Фаза 6: Оптимизация и мониторинг (Месяц 6)

**Цель:** Оптимизация и подготовка к продакшену

**Задачи:**
1. Настроить мониторинг (Prometheus, Grafana)
2. Настроить distributed tracing (Jaeger)
3. Оптимизировать запросы
4. Настроить rate limiting
5. Настроить circuit breakers
6. Написать документацию

**Результат:**
- Система готова к продакшену
- Мониторинг и алерты настроены
- Документация готова

---

## 7️⃣ ПРАВИЛЬНАЯ ЦЕПОЧКА ПУБЛИКАЦИИ МЕНЮ

### Архитектура (Event-Driven + CQRS)

```
┌─────────────────────────────────────────────────────────────┐
│ ШАГ 1: Технолог создает рецепт                             │
│ POST /api/v1/recipe-service/recipes                        │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ Recipe Service (Write Side)                                │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Создает RecipeAggregate                              │ │
│ │ 2. Валидирует ингредиенты                               │ │
│ │ 3. Сохраняет в БД (Recipe + RecipeIngredient)           │ │
│ │ 4. Публикует событие: RecipeCreated                     │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼ (Kafka: recipe.created)
┌─────────────────────────────────────────────────────────────┐
│ Cost Calculation Service (Event Handler)                   │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Подписывается на recipe.created                      │ │
│ │ 2. Вызывает Stock Service (gRPC) для расчета себестоим.│ │
│ │ 3. Публикует событие: CostCalculated                    │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼ (Kafka: cost.calculated)
┌─────────────────────────────────────────────────────────────┐
│ Nomenclature Service (Event Handler)                        │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Подписывается на cost.calculated                     │ │
│ │ 2. Обновляет NomenclatureItem.LastPrice = себестоимость │ │
│ │ 3. Публикует событие: NomenclatureCostUpdated           │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ ШАГ 2: Маркетолог публикует в меню                          │
│ PUT /api/v1/nomenclature-service/nomenclature/:id         │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ Nomenclature Service (Write Side)                           │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Обновляет NomenclatureItem:                           │ │
│ │    - ImageURL, Description                              │ │
│ │    - LastPrice (с наценкой)                             │ │
│ │    - IsSaleable = true                                  │ │
│ │    - IsReadyForSale = true                              │ │
│ │ 2. Сохраняет в БД                                        │ │
│ │ 3. Публикует событие: NomenclatureUpdated                │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼ (Kafka: nomenclature.updated)
┌─────────────────────────────────────────────────────────────┐
│ Menu Service (Event Handler - Write Side)                   │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Подписывается на nomenclature.updated                │ │
│ │ 2. Обновляет MenuItem в read model (async)              │ │
│ │ 3. Инвалидирует Redis cache                             │ │
│ │ 4. Публикует событие: MenuItemUpdated                   │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ ШАГ 3: Маркетолог утверждает меню                          │
│ POST /api/v1/menu-service/menus/:id/publish                │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ Menu Service (Write Side)                                  │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Создает MenuVersion (черновик → утвержден)          │ │
│ │ 2. Публикует событие: MenuPublished                     │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼ (Kafka: menu.published)
┌─────────────────────────────────────────────────────────────┐
│ Menu Service (Event Handler - Read Side)                   │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Подписывается на menu.published                       │ │
│ │ 2. Обновляет MenuView (read model)                      │ │
│ │ 3. Обновляет Redis cache (TTL 1 час)                    │ │
│ │ 4. Публикует событие: MenuCacheUpdated                   │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ ШАГ 4: Клиент получает меню                                │
│ GET /api/v1/menu-service/menu (Read Side)                  │
└─────────────────────────────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────────────────────────────┐
│ Menu Service (Read Side)                                   │
│ ┌─────────────────────────────────────────────────────────┐ │
│ │ 1. Проверяет Redis cache (TTL 1 час)                   │ │
│ │ 2. Если cache hit → возвращает из Redis                 │ │
│ │ 3. Если cache miss → загружает из MenuView (read model)│ │
│ │ 4. Сохраняет в Redis cache                              │ │
│ │ 5. Возвращает клиенту                                   │ │
│ └─────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
```

### Состояния меню (State Machine)

```
┌─────────────┐
│  DRAFT      │ ← Технолог создал рецепт
└──────┬──────┘
       │
       ▼
┌─────────────┐
│  PENDING    │ ← Маркетолог добавил цену, фото
└──────┬──────┘
       │
       ▼
┌─────────────┐
│  APPROVED   │ ← Админ ИП утвердил
└──────┬──────┘
       │
       ▼
┌─────────────┐
│  PUBLISHED  │ ← Опубликовано в меню
└─────────────┘
```

---

## 8️⃣ ИЗБЕЖАНИЕ ДУБЛИРОВАНИЯ И РАССИНХРОНИЗАЦИИ

### Проблема: Дублирование данных

**Текущее состояние:**
- `Recipe` хранит ингредиенты
- `PizzaRecipe` хранит ингредиенты (JSON)
- `NomenclatureItem` хранит цену
- `MenuService` хранит меню в памяти

**Решение: Event Sourcing + CQRS**

```
Write Side (Source of Truth):
- RecipeAggregate (единственный источник)
- NomenclatureAggregate (единственный источник)

Read Side (Projections):
- MenuView (проекция для клиентов)
- RecipeView (проекция для технолога)
- NomenclatureView (проекция для закупщика)
```

### Проблема: Рассинхронизация

**Текущее состояние:**
- При обновлении `NomenclatureItem` → нужно вызвать `MenuService.ForceReload()`
- Если забыли вызвать → рассинхронизация

**Решение: Event-Driven обновление**

```
NomenclatureUpdated → Kafka → MenuService обновляет read model (async)
```

**Гарантии:**
- At-least-once delivery (Kafka)
- Idempotent handlers (проверка версии события)
- Retry mechanism (при ошибке обработки)

### Проблема: Консистентность между сервисами

**Решение: Saga Pattern**

```
RecipeCreated → CostCalculated → NomenclatureCostUpdated → MenuItemUpdated
     │              │                      │                      │
     └──────────────┴──────────────────────┴──────────────────────┘
                    Если ошибка на любом шаге → компенсирующие транзакции
```

---

## 9️⃣ СОБЫТИЯ KAFKA (примеры payload)

### Recipe Domain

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
    "menu_item_id": "nomenclature-uuid",
    "ingredients": [
      {
        "nomenclature_id": "uuid",
        "quantity": 200,
        "unit": "g"
      }
    ],
    "created_by": "technologist-uuid"
  }
}
```

```json
{
  "event_type": "recipe.updated",
  "event_id": "uuid",
  "aggregate_id": "recipe-uuid",
  "aggregate_version": 2,
  "timestamp": "2025-01-XXT11:00:00Z",
  "payload": {
    "recipe_id": "uuid",
    "changes": {
      "description": "Обновленное описание"
    },
    "updated_by": "technologist-uuid"
  }
}
```

### Nomenclature Domain

```json
{
  "event_type": "nomenclature.cost_updated",
  "event_id": "uuid",
  "aggregate_id": "nomenclature-uuid",
  "aggregate_version": 3,
  "timestamp": "2025-01-XXT10:05:00Z",
  "payload": {
    "nomenclature_id": "uuid",
    "last_price": 120.50,
    "cost_source": "recipe",
    "recipe_id": "uuid",
    "calculated_by": "cost-calculation-service"
  }
}
```

```json
{
  "event_type": "nomenclature.updated",
  "event_id": "uuid",
  "aggregate_id": "nomenclature-uuid",
  "aggregate_version": 4,
  "timestamp": "2025-01-XXT12:00:00Z",
  "payload": {
    "nomenclature_id": "uuid",
    "name": "Маргарита",
    "image_url": "https://cdn.example.com/margarita.jpg",
    "description": "Классическая пицца с томатами и моцареллой",
    "last_price": 450.00,
    "is_saleable": true,
    "is_ready_for_sale": true,
    "updated_by": "marketer-uuid"
  }
}
```

### Menu Domain

```json
{
  "event_type": "menu.item_updated",
  "event_id": "uuid",
  "aggregate_id": "menu-uuid",
  "aggregate_version": 5,
  "timestamp": "2025-01-XXT12:01:00Z",
  "payload": {
    "menu_item_id": "uuid",
    "nomenclature_id": "uuid",
    "recipe_id": "uuid",
    "name": "Маргарита",
    "price": 450.00,
    "image_url": "https://cdn.example.com/margarita.jpg",
    "is_available": true,
    "branch_id": "uuid"
  }
}
```

```json
{
  "event_type": "menu.published",
  "event_id": "uuid",
  "aggregate_id": "menu-uuid",
  "aggregate_version": 6,
  "timestamp": "2025-01-XXT12:30:00Z",
  "payload": {
    "menu_version": "v1.2.3",
    "branch_id": "uuid",
    "published_at": "2025-01-XXT12:30:00Z",
    "items_count": 45,
    "published_by": "admin-uuid"
  }
}
```

### Stock Domain

```json
{
  "event_type": "stock.updated",
  "event_id": "uuid",
  "aggregate_id": "stock-uuid",
  "aggregate_version": 7,
  "timestamp": "2025-01-XXT13:00:00Z",
  "payload": {
    "stock_id": "uuid",
    "nomenclature_id": "uuid",
    "branch_id": "uuid",
    "quantity": 150.5,
    "unit": "g",
    "updated_by": "inventory-service"
  }
}
```

---

## 🔟 РОЛИ И ПРАВА ДОСТУПА

### Роли

1. **Технолог (Technologist)**
   - Создание/редактирование рецептов
   - Управление ингредиентами
   - Просмотр себестоимости
   - ❌ Нет доступа к ценам для клиентов

2. **Маркетолог (Marketer)**
   - Редактирование описаний, фото
   - Установка цен (с наценкой)
   - Публикация в меню (черновик → pending)
   - ❌ Нет доступа к рецептам

3. **Админ ИП (Franchise Admin)**
   - Утверждение меню (pending → approved)
   - Установка региональных цен
   - Управление филиалами ИП
   - ❌ Нет доступа к другим ИП

4. **Супер-админ (Super Admin)**
   - Полный доступ
   - Управление всеми ИП
   - Установка глобальных цен
   - Управление ролями

### Права доступа (RBAC)

```yaml
roles:
  technologist:
    permissions:
      - recipe:create
      - recipe:update
      - recipe:read
      - nomenclature:read
      - stock:read
    resources:
      - own_branch

  marketer:
    permissions:
      - nomenclature:update
      - menu:publish_draft
      - menu:read
    resources:
      - own_branch

  franchise_admin:
    permissions:
      - menu:approve
      - price:set_regional
      - branch:manage
    resources:
      - own_franchise

  super_admin:
    permissions:
      - "*"
    resources:
      - "*"
```

### Multi-tenant изоляция

```sql
-- Каждая таблица имеет tenant_id
CREATE TABLE recipes (
  id UUID PRIMARY KEY,
  tenant_id UUID NOT NULL, -- ИП
  branch_id UUID,          -- Филиал (опционально)
  name VARCHAR(255),
  ...
);

-- Индексы для быстрого поиска
CREATE INDEX idx_recipes_tenant ON recipes(tenant_id);
CREATE INDEX idx_recipes_branch ON recipes(branch_id);
```

---

## 📊 ВЫВОДЫ И РЕКОМЕНДАЦИИ

### ✅ Что уже хорошо

1. **Использование транзакций** - правильный подход для монолита
2. **Оптимизация N+1** - Preload в GORM
3. **Потокобезопасность** - атомарная замена мап в MenuService
4. **Разделение на сервисы** - есть структура (хотя и большие)

### 🔴 Что уже плохо и сломается

1. **God Objects** - сервисы по 1000+ строк
2. **Tight Coupling** - прямые вызовы между сервисами
3. **Дублирование логики** - UoM нормализация в 2 местах
4. **Отсутствие событий** - синхронные вызовы
5. **In-memory кэш** - не масштабируется
6. **Единая БД** - нет multi-tenant изоляции

### 🎯 Конкретные рекомендации

1. **Немедленно (1-2 недели):**
   - Вынести общую логику UoM в отдельный сервис
   - Добавить Kafka для событий (даже если обработчики еще в монолите)
   - Настроить Redis как distributed cache

2. **Краткосрочно (1-2 месяца):**
   - Разделить God Objects на меньшие сервисы
   - Реализовать event-driven обновление меню
   - Добавить multi-tenant поддержку

3. **Среднесрочно (3-6 месяцев):**
   - Вынести Recipe, Nomenclature, Menu в отдельные сервисы
   - Реализовать CQRS для Menu
   - Настроить мониторинг и tracing

### 📈 Метрики успеха

- Время отклика меню: < 50ms (сейчас ~200ms)
- Время публикации: < 1s (сейчас блокирует HTTP)
- Консистентность: 99.9% (eventual consistency)
- Масштабируемость: поддержка 100+ филиалов

---

**Автор:** Senior Backend Architect  
**Дата:** 2025-01-XX  
**Версия:** 1.0

