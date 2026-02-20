# Proto Registry

Централизованное хранилище всех gRPC контрактов для микросервисов ZephyrVPN.

## Структура

```
proto-registry/
├── auth/v1/              # Контракты авторизации
├── menu/v1/              # Контракты меню
├── nomenclature/v1/      # Контракты номенклатуры
└── order/v1/             # Контракты заказов
```

## Установка Buf (для линтинга и генерации)

```powershell
# Windows (PowerShell)
winget install bufbuild.buf

# Или через Chocolatey
choco install buf

# Или через Scoop
scoop install buf
```

## Использование

### Линтинг proto файлов

```powershell
make lint
```

Или вручную:
```powershell
cd auth/v1 && buf lint && cd ..\..
cd menu/v1 && buf lint && cd ..\..
cd nomenclature/v1 && buf lint && cd ..\..
cd order/v1 && buf lint && cd ..\..
```

### Генерация Go кода

```powershell
make generate
```

Или вручную:
```powershell
cd auth/v1 && buf generate && cd ..\..
cd menu/v1 && buf generate && cd ..\..
cd nomenclature/v1 && buf generate && cd ..\..
cd order/v1 && buf generate && cd ..\..
```

Сгенерированный код будет в `gen/go/` в каждой директории модуля.

## Использование в сервисах

### Вариант 1: Git Submodule

Добавить proto-registry как submodule в каждый сервис:

```bash
git submodule add <url-to-proto-registry> proto-registry
```

### Вариант 2: Копирование при сборке

В Dockerfile каждого сервиса копировать нужные proto файлы:

```dockerfile
COPY proto-registry/auth/v1 ./proto-registry/auth/v1
COPY proto-registry/menu/v1 ./proto-registry/menu/v1
```

### Вариант 3: Относительные пути (монорепозиторий)

Если все сервисы в одном репозитории:

```
ZephyrVPN/
├── proto-registry/
├── auth-service/
├── menu-service/
└── ...
```

Использовать относительные пути в импортах.

## Генерация кода в сервисах

Каждый сервис генерирует код из proto файлов:

```dockerfile
# Установить protoc и генераторы
RUN apk add --no-cache protoc protobuf-dev
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Генерировать код
RUN protoc --go_out=. --go_opt=paths=source_relative \
    --go-grpc_out=. --go-grpc_opt=paths=source_relative \
    proto-registry/auth/v1/auth/auth.proto
```

## Преимущества

✅ **Single Source of Truth** - все контракты в одном месте  
✅ **Версионирование** - через git теги  
✅ **Простота** - не нужны внешние сервисы  
✅ **Локальная разработка** - все работает офлайн  
✅ **Проверка совместимости** - через buf lint и breaking change detection

## Структура модуля

Каждый модуль имеет структуру:

```
module/v1/
├── buf.yaml          # Конфигурация buf
├── module/           # Директория с именем package
│   └── module.proto  # Proto файл
└── gen/go/           # Сгенерированный код (после buf generate)
```

## Конфигурация

- `buf.gen.yaml` - настройки генерации кода (использует локальные protoc плагины)
- `buf.yaml` в каждом модуле - настройки линтинга и breaking change detection
