# Nomenclature Service

Микросервис номенклатуры товаров - центральный справочник товаров системы.

## 🎯 Назначение

Nomenclature Service отвечает за:
- **CRUD операции** с товарами номенклатуры
- **Управление категориями** товаров
- **Валидацию единиц измерения** (BaseUnit, InboundUnit, ProductionUnit)
- **Автоматическую генерацию SKU**
- **Автоматическое определение conversion_factor** из правил конвертации

## 🏗️ Архитектура

### Сервисы (разбиты по Single Responsibility):

1. **`NomenclatureCRUDService`** - CRUD операции с товарами
2. **`NomenclatureCategoryService`** - управление категориями
3. **`UoMNormalizer`** - нормализация единиц измерения
4. **`SKUGenerator`** - генерация SKU
5. **`UoMConversionService`** - управление правилами конвертации единиц

### Модели:

- `NomenclatureItem` - товар в номенклатуре
- `NomenclatureCategory` - категория товаров
- `UoMConversionRule` - правило конвертации единиц измерения

## 📡 API Endpoints

### Товары:
- `GET /api/v1/inventory/nomenclature` - список товаров
- `GET /api/v1/inventory/nomenclature/:id` - товар по ID
- `POST /api/v1/inventory/nomenclature` - создание товара
- `PUT /api/v1/inventory/nomenclature/:id` - обновление товара
- `DELETE /api/v1/inventory/nomenclature/:id` - удаление товара

### Категории:
- `GET /api/v1/inventory/nomenclature/categories` - список категорий
- `POST /api/v1/inventory/nomenclature/categories` - создание категории
- `PUT /api/v1/inventory/nomenclature/categories/:id` - обновление категории
- `DELETE /api/v1/inventory/nomenclature/categories/:id` - удаление категории

### Health Check:
- `GET /health` - проверка работоспособности

## 🔧 Технологии

- **Go 1.24**
- **Gin** - HTTP framework
- **GORM** - ORM для PostgreSQL
- **PostgreSQL** - основная БД
- **Redis** - кэширование (опционально)

## 🚀 Запуск

### Локально:
```bash
go run cmd/server/main.go
```

### Docker:
```bash
docker-compose up -d nomenclature-service
```

## ⚙️ Конфигурация

Переменные окружения:
- `PORT` - порт HTTP сервера (по умолчанию: 8085)
- `DATABASE_URL` - URL подключения к PostgreSQL
- `REDIS_URL` - URL подключения к Redis (опционально)
- `REDIS_SENTINEL_ADDRS` - адреса Redis Sentinel (опционально)
- `REDIS_MASTER_NAME` - имя мастера Redis (по умолчанию: mymaster)
- `ENV` - окружение (development/production)

## 📋 Особенности

### Валидация единиц измерения

**КРИТИЧЕСКИ ВАЖНО:** BaseUnit должен быть **ВСЕГДА** в мелких единицах (g/ml), а не крупных (kg/l).

Это фундаментальное требование для правильной работы:
- WAC (Weighted Average Cost) в stock-service
- Расчет стоимости в procurement-service
- Учет остатков в inventory-service

Сервис автоматически исправляет неправильные единицы:
- `kg` → `g`
- `l` → `ml`

### Автоматическое определение conversion_factor

При создании/обновлении товара:
1. Сначала ищется правило конвертации (`UoMConversionRule`)
2. Если не найдено, вычисляется автоматически на основе единиц
3. Если установлен вручную, проверяется соответствие единицам

### Генерация SKU

Если SKU не указан при создании товара, генерируется автоматически на основе названия.

## 🔗 Интеграции

### Используется другими сервисами:

- **procurement-service** - создает товары из каталога поставщиков
- **menu-service** - загружает товары с `IsSaleable=true` для меню
- **inventory-service** - использует для учета остатков
- **stock-service** - использует для расчета WAC

## 📝 TODO

- [ ] Добавить gRPC API для внутренней коммуникации
- [ ] Добавить импорт из файлов (CSV/XLSX) - вынести в отдельный `FileImportService`
- [ ] Добавить кэширование часто запрашиваемых товаров
- [ ] Добавить поддержку PLU сервиса для генерации SKU

