# Atlas Migration Guide

## Что такое Atlas?

**Atlas** — современный инструмент для управления схемой БД как кода. Преимущества:

- ✅ **Декларативный подход** — описываете модели в Go, Atlas генерирует миграции
- ✅ **Версионирование** — все миграции в Git
- ✅ **Автоматическая генерация** — из GORM моделей
- ✅ **Rollback** — легко откатывать миграции
- ✅ **Валидация** — проверка миграций перед применением

## Установка

### Вариант 1: Через Go (рекомендуется)
```bash
go install ariga.io/atlas/cmd/atlas@latest
```

### Вариант 2: Через Chocolatey
```bash
choco install atlas
```

### Вариант 3: Ручная установка
1. Скачайте: https://release.ariga.io/atlas/atlas-windows-amd64-latest.exe
2. Переименуйте в `atlas.exe`
3. Добавьте в PATH

### Проверка установки
```bash
atlas version
```

## Использование

### 1. Создание новой миграции

После изменения моделей в `internal/models/`:

```bash
# PowerShell
.\scripts\migrate.ps1 new

# Или через Makefile
make migrate-new

# Или напрямую
atlas migrate diff --env local --to "file://migrations"
```

Atlas автоматически:
- Сравнит текущие модели с БД
- Сгенерирует SQL миграцию
- Сохранит в `migrations/`

### 2. Применение миграций

```bash
.\scripts\migrate.ps1 up
# или
atlas migrate apply --env local
```

### 3. Просмотр статуса

```bash
.\scripts\migrate.ps1 status
# или
atlas migrate status --env local
```

### 4. Откат миграции

```bash
.\scripts\migrate.ps1 down
# или
atlas migrate down --env local 1
```

### 5. Валидация миграций

```bash
.\scripts\migrate.ps1 validate
# или
atlas migrate validate --env local
```

### 6. Синхронизация схемы (для разработки)

Без создания миграций, напрямую применяет изменения:

```bash
.\scripts\migrate.ps1 sync
# или
atlas schema apply --env local
```

### 7. Просмотр различий

Посмотреть, что изменилось между моделями и БД:

```bash
.\scripts\migrate.ps1 diff
# или
atlas schema diff --env local
```

## Конфигурация

Конфигурация находится в `atlas.hcl`:

- `env "local"` — локальная разработка
- `env "staging"` — staging окружение
- `env "production"` — production

Переменные окружения:
- `STAGING_DATABASE_URL` — для staging
- `PRODUCTION_DATABASE_URL` — для production

## Workflow

### Разработка новой фичи

1. Измените модели в `internal/models/`
2. Сгенерируйте миграцию: `.\scripts\migrate.ps1 new`
3. Проверьте сгенерированный SQL в `migrations/`
4. Примените: `.\scripts\migrate.ps1 up`
5. Закоммитьте миграцию в Git

### Первая инициализация

1. Убедитесь, что схема `technologist` создана:
   ```sql
   CREATE SCHEMA IF NOT EXISTS technologist;
   ```

2. Сгенерируйте первую миграцию:
   ```bash
   .\scripts\migrate.ps1 new
   ```

3. Примените:
   ```bash
   .\scripts\migrate.ps1 up
   ```

## Структура миграций

Миграции хранятся в `migrations/`:
```
migrations/
├── 20250101000000.sql
├── 20250102000000.sql
└── atlas.sum
```

Файл `atlas.sum` содержит хеши миграций для валидации.

## Troubleshooting

### Ошибка: "Atlas не найден"
```bash
.\scripts\setup-atlas.ps1
```

### Ошибка: "schema not found"
Убедитесь, что схема `technologist` создана:
```sql
CREATE SCHEMA IF NOT EXISTS technologist;
```

### Ошибка: "connection refused"
Проверьте `DATABASE_URL` в `atlas.hcl` или переменные окружения.

## Дополнительно

- [Документация Atlas](https://atlasgo.io/)
- [GORM Provider](https://atlasgo.io/guides/gorm)
- [Best Practices](https://atlasgo.io/guides/best-practices)

