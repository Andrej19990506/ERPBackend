# Архитектура Auth Service

## Обзор

Auth Service - это отдельный микросервис для авторизации и аутентификации. Он не зависит напрямую от основного сервера и общается через HTTP/gRPC API.

## Принципы архитектуры

1. **Разделение ответственности**:
   - `internal/api/` - HTTP handlers (только вызовы сервисов, валидация запросов)
   - `internal/grpc/` - gRPC handlers (только вызовы сервисов)
   - `internal/services/` - вся бизнес-логика
   - `internal/models/` - модели данных
   - `internal/utils/` - утилиты

2. **Нет единой точки отказа**:
   - Auth-service и основной server не знают друг о друге напрямую
   - Общение через HTTP/gRPC API
   - Каждый сервис может работать независимо

3. **Best Practices**:
   - API слой - только вызовы, без бизнес-логики
   - Вся логика в services
   - Четкое разделение слоев

## Структура

```
auth-service/
├── cmd/server/main.go          # Точка входа
├── internal/
│   ├── api/                    # HTTP handlers (только вызовы)
│   │   ├── auth_handler.go     # HTTP handlers
│   │   └── routes.go           # Регистрация роутов
│   ├── grpc/                   # gRPC handlers (только вызовы)
│   │   └── auth_server.go      # gRPC handlers
│   ├── services/               # Бизнес-логика
│   │   └── auth_service.go    # Вся логика авторизации
│   ├── middleware/             # Middleware
│   │   └── auth.go             # JWT claims
│   ├── models/                 # Модели данных
│   │   ├── user.go
│   │   ├── staff.go
│   │   └── super_admin.go
│   ├── config/                 # Конфигурация
│   │   └── config.go
│   ├── database/               # Подключение к БД
│   │   ├── postgres.go
│   │   └── redis.go
│   └── utils/                  # Утилиты
│       └── jwt.go              # JWT генерация/парсинг
├── proto/                      # gRPC proto файлы
│   └── auth.proto
└── README.md
```

## Поток данных

### HTTP API запрос:
1. `main.go` → регистрирует роуты
2. `api/routes.go` → вызывает handler
3. `api/auth_handler.go` → валидирует запрос, вызывает сервис
4. `services/auth_service.go` → выполняет бизнес-логику
5. Возврат ответа через handler

### gRPC запрос:
1. `main.go` → запускает gRPC сервер
2. `grpc/auth_server.go` → получает запрос, вызывает сервис
3. `services/auth_service.go` → выполняет бизнес-логику
4. Возврат ответа через gRPC

## Интеграция с основным сервером

Основной сервер (`server`) вызывает auth-service через:
1. **HTTP API** - для авторизации пользователей (`POST /api/v1/auth/login`)
2. **gRPC API** - для проверки токенов в middleware (`ValidateToken`)

**Важно**: Нет прямой зависимости между сервисами. Они общаются только через API.

## API Endpoints

### HTTP API

- `POST /api/v1/auth/login` - Вход пользователя
- `POST /api/v1/auth/super-admin/login` - Вход SuperAdmin
- `POST /api/v1/auth/refresh` - Обновление токена
- `POST /api/v1/auth/logout` - Выход
- `GET /api/v1/auth/me` - Информация о текущем пользователе

### gRPC API

- `ValidateToken` - Проверка JWT токена
- `GetUserInfo` - Получение информации о пользователе
- `CheckPermission` - Проверка прав доступа

## Запуск

```bash
# Установка зависимостей
go mod download

# Генерация gRPC кода (если protoc установлен)
make proto

# Запуск сервера
go run cmd/server/main.go
```

## Переменные окружения

```env
DATABASE_URL=postgres://user:password@localhost:5432/zephyrvpn?sslmode=disable
REDIS_URL=redis://localhost:6379/0
JWT_SECRET=your-secret-key-change-in-production
PORT=8081
GRPC_PORT=50052
```
