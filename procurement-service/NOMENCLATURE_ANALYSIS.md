# Анализ номенклатуры справочника в монолите

## 📋 Обзор

Номенклатура в монолите - это центральный справочник товаров, который используется во всех модулях системы. Анализ показывает, что это **god-object** с множеством ответственностей.

---

## 🏗️ Архитектура

### Модели (`server/internal/models/nomenclature.go`)

#### `NomenclatureItem` - основная модель товара
**Поля:**
- **Идентификация**: `ID`, `SKU` (уникальный), `Name`
- **Категоризация**: `CategoryID`, `CategoryName`, `CategoryColor`
- **Единицы измерения** (3 типа единиц!):
  - `BaseUnit` - базовая единица склада (g, ml, pcs) - **ВСЕГДА мелкие единицы**
  - `InboundUnit` - единица закупки (kg, l, pcs)
  - `InboundUnitDisplay` - единица для UI ("1 упак 400г", "ведро 10кг")
  - `ProductionUnit` - единица использования в производстве
  - `ConversionFactor` - коэффициент конвертации
- **Склад**: `MinStockLevel`, `StorageZone`, `LastPrice`
- **Публикация меню**: `IsSaleable`, `IsReadyForSale`, `ImageURL`, `Description`, `Composition`, `WeightGrams`
- **КБЖУ**: `CaloriesPer100g`, `ProteinPer100g`, `FatPer100g`, `CarbsPer100g`
- **Типизация**: `ItemType` (RAW/SEMI_FINISHED/FINISHED), `HasRecipe`
- **Yield Management**: `GrossWeight`, `NetWeight`, `YieldPercentage`

**Проблемы:**
- ❌ Модель содержит **слишком много ответственностей**: склад, меню, закупки, производство
- ❌ Нарушение Single Responsibility Principle
- ❌ Сложно тестировать и поддерживать

#### `NomenclatureCategory` - категории товаров
**Поля:**
- `ID`, `Name`, `Color`
- `DefaultLossRate` - процент потерь по умолчанию
- `AccountingType` - тип учета (official/internal/hybrid)
- `ExpenseCategoryID` - связь с категорией расходов
- `TrackExpiration`, `NotifyLowStock`, `LowStockThreshold`
- `ParentID` - иерархия категорий

---

## 🔧 Сервисный слой (`server/internal/services/nomenclature_service.go`)

### `NomenclatureService` - **1700+ строк кода!**

#### Основные методы:

1. **CRUD операции:**
   - `GetAllItems()` - получение всех товаров
   - `GetItemByID()`, `GetItemBySKU()` - получение по ID/SKU
   - `CreateItem()` - создание товара
   - `UpdateItem()` - обновление товара
   - `DeleteItem()` - удаление (soft delete)

2. **Категории:**
   - `GetAllCategories()` - все категории
   - `CreateCategory()`, `UpdateCategory()`, `DeleteCategory()`
   - `GetCategoryByID()`

3. **Импорт из файлов:**
   - `ValidateImport()` - валидация перед импортом
   - `ProcessImport()` - массовый импорт с batch insert
   - `DetectFileHeaders()` - определение заголовков CSV/XLSX
   - `ParseFileWithMapping()` - парсинг с маппингом колонок
   - `parseCSVFile()`, `parseXLSXFile()` - парсинг файлов
   - `parseCSVWithMapping()`, `parseXLSXWithMapping()` - парсинг с маппингом

4. **Валидация единиц измерения:**
   - `validateAndFixUnitSettings()` - **критически важная функция**
   - `calculateConversionFactor()` - вычисление коэффициента конвертации
   - `findConversionFactorFromRules()` - поиск в правилах конвертации

5. **Генерация SKU:**
   - `generateBasicSKU()` - генерация SKU из названия

#### Проблемы сервиса:

1. **God Object антипаттерн:**
   - ❌ 1700+ строк кода в одном файле
   - ❌ Смешивает CRUD, импорт, валидацию, парсинг файлов
   - ❌ Сложно тестировать
   - ❌ Сложно поддерживать

2. **Дублирование логики:**
   - `validateAndFixUnitSettings()` дублируется в `procurement_catalog_service.go`
   - `calculateConversionFactor()` дублируется в нескольких местах
   - `normalizeUnit()` - утилита, но находится в сервисе

3. **Зависимости:**
   - `UoMConversionService` - для правил конвертации
   - `PLUService` - для генерации SKU (опционально)
   - Прямые запросы к БД для правил конвертации

4. **Импорт файлов:**
   - ❌ Огромная логика парсинга CSV/XLSX внутри сервиса
   - ❌ Должна быть в отдельном сервисе `FileImportService`
   - ❌ Сложная логика определения заголовков, кодировок, разделителей

---

## 🌐 API слой (`server/internal/api/nomenclature_controller.go`)

### `NomenclatureController` - **679 строк**

#### Эндпоинты:

**CRUD товаров:**
- `GET /api/v1/inventory/nomenclature` - список товаров
- `GET /api/v1/inventory/nomenclature/:id` - товар по ID
- `POST /api/v1/inventory/nomenclature` - создание
- `PUT /api/v1/inventory/nomenclature/:id` - обновление
- `DELETE /api/v1/inventory/nomenclature/:id` - удаление

**Категории:**
- `GET /api/v1/inventory/nomenclature/categories` - список категорий
- `POST /api/v1/inventory/nomenclature/categories` - создание
- `PUT /api/v1/inventory/nomenclature/categories/:id` - обновление
- `DELETE /api/v1/inventory/nomenclature/categories/:id` - удаление

**Импорт:**
- `POST /api/v1/inventory/nomenclature/upload-file` - загрузка файла, определение заголовков
- `POST /api/v1/inventory/nomenclature/parse-file` - парсинг файла с маппингом
- `POST /api/v1/inventory/nomenclature/validate-import` - валидация перед импортом
- `POST /api/v1/inventory/nomenclature/import` - массовый импорт

**Дополнительно:**
- `GET /api/v1/inventory/nomenclature/suggest-sku` - предложение SKU (использует PLU сервис)

#### Проблемы контроллера:

1. **Слишком много ответственностей:**
   - ❌ CRUD операции
   - ❌ Управление категориями
   - ❌ Импорт файлов
   - ❌ Генерация SKU

2. **Интеграция с другими сервисами:**
   - `MenuService` - для перезагрузки меню после обновления
   - `PLUService` - для генерации SKU
   - Связь через `SetMenuService()` - неявная зависимость

---

## 🔗 Интеграции с другими модулями

### Где используется номенклатура:

1. **Procurement (Закупки):**
   - `procurement_catalog_service.go` - создает товары из каталога поставщиков
   - Использует `NomenclatureItem` для синхронизации

2. **Menu Service:**
   - Загружает товары с `IsSaleable=true` и `IsReadyForSale=true`
   - Использует `ImageURL`, `Description`, `Price` для меню

3. **Recipe Service:**
   - Связывает рецепты с товарами через `nomenclature_id`
   - Использует `ItemType` для определения типа товара

4. **Inventory Service:**
   - Использует `BaseUnit`, `ConversionFactor` для учета остатков
   - Использует `MinStockLevel` для уведомлений

5. **Stock Service:**
   - Использует `BaseUnit` для расчета WAC (Weighted Average Cost)
   - **КРИТИЧЕСКИ ВАЖНО**: BaseUnit должен быть в мелких единицах (g/ml)

---

## ⚠️ Критические проблемы

### 1. Валидация единиц измерения

**Проблема:** BaseUnit должен быть **ВСЕГДА** в мелких единицах (g/ml), но это не всегда соблюдается.

**Решение в коде:**
```go
// validateAndFixUnitSettings() - исправляет автоматически
if baseUnitNormalized == "кг" || baseUnitNormalized == "kg" {
    item.BaseUnit = "g"  // Автоматическое исправление
}
```

**Проблемы:**
- ❌ Логика валидации дублируется в нескольких местах
- ❌ Нет единого места для правил конвертации
- ❌ Сложно тестировать

### 2. Conversion Factor

**Проблема:** `ConversionFactor` может быть установлен неправильно.

**Логика:**
1. Сначала ищется в правилах конвертации (`UoMConversionRule`)
2. Если не найдено, вычисляется автоматически
3. Если установлен вручную, проверяется соответствие единицам

**Проблемы:**
- ❌ Сложная логика в нескольких местах
- ❌ Нет единого источника истины

### 3. Импорт файлов

**Проблема:** Огромная логика парсинга CSV/XLSX внутри сервиса номенклатуры.

**Что делает:**
- Определение кодировки (Windows-1251 → UTF-8)
- Определение разделителя (запятая, точка с запятой, табуляция)
- Определение строки заголовков
- Маппинг колонок файла на поля модели
- Валидация данных
- Batch insert с дедупликацией

**Проблемы:**
- ❌ Должна быть в отдельном `FileImportService`
- ❌ Сложно тестировать
- ❌ Нельзя переиспользовать для других сущностей

---

## 📊 Статистика

- **Модели:** 2 (`NomenclatureItem`, `NomenclatureCategory`)
- **Сервис:** 1754 строки кода
- **Контроллер:** 679 строк кода
- **Эндпоинты:** 13
- **Зависимости:** `UoMConversionService`, `PLUService`, `MenuService`

---

## 🎯 Рекомендации по рефакторингу

### 1. Разделить ответственности

**Создать отдельные сервисы:**
- `NomenclatureCRUDService` - только CRUD операции
- `NomenclatureCategoryService` - управление категориями
- `FileImportService` - импорт из файлов (CSV/XLSX)
- `UnitConversionService` - валидация и конвертация единиц (уже есть `UoMNormalizer` в procurement-service)
- `SKUGeneratorService` - генерация SKU (уже есть в procurement-service)

### 2. Вынести импорт файлов

**Создать:**
- `FileImportService` - общий сервис для импорта
- `NomenclatureFileParser` - специфичный парсер для номенклатуры
- Использовать в других модулях (закупки, инвентарь)

### 3. Упростить модель

**Разделить на:**
- `NomenclatureItem` - базовая информация (ID, SKU, Name, Category)
- `NomenclatureUnits` - единицы измерения (отдельная таблица или embedded)
- `NomenclatureMenu` - данные для меню (отдельная таблица)
- `NomenclatureNutrition` - КБЖУ (отдельная таблица)

### 4. Централизовать валидацию единиц

**Создать:**
- `UnitValidator` - единый валидатор единиц измерения
- Использовать во всех сервисах (nomenclature, procurement, inventory)

---

## 🔄 Связь с procurement-service

### Что уже сделано:

✅ Создан `UoMNormalizer` - нормализация единиц измерения
✅ Создан `SKUGenerator` - генерация SKU
✅ Создан `NomenclatureService` в procurement-service - упрощенная версия для каталога поставщиков

### Что нужно сделать:

1. **Вынести общую логику:**
   - `UoMNormalizer` - использовать в обоих сервисах
   - `SKUGenerator` - использовать в обоих сервисах
   - `UnitValidator` - создать общий валидатор

2. **Синхронизация:**
   - Procurement-service создает товары в номенклатуре
   - Нужен механизм синхронизации или общий сервис номенклатуры

3. **Микросервис номенклатуры:**
   - Вынести номенклатуру в отдельный микросервис
   - Использовать gRPC для коммуникации
   - Procurement-service будет клиентом номенклатуры

---

## 📝 Выводы

1. **Номенклатура - это god-object** с множеством ответственностей
2. **1700+ строк кода** в одном сервисе - сложно поддерживать
3. **Дублирование логики** в нескольких местах
4. **Импорт файлов** должен быть в отдельном сервисе
5. **Валидация единиц** должна быть централизована
6. **Нужен рефакторинг** перед выносом в микросервис

---

## 🚀 План действий

1. ✅ Создать `UoMNormalizer` в procurement-service
2. ✅ Создать `SKUGenerator` в procurement-service
3. ⏳ Вынести общие утилиты в shared package
4. ⏳ Создать `FileImportService` для импорта файлов
5. ⏳ Разбить `NomenclatureService` на маленькие сервисы
6. ⏳ Создать микросервис номенклатуры (nomenclature-service)

