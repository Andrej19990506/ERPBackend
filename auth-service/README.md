# Auth Service

Микросервис авторизации и аутентификации для ERP системы.

## Архитектура

- **HTTP API** (REST) - для авторизации пользователей
- **gRPC API** - для проверки токенов другими сервисами
- **JWT токены** - для аутентификации
- **RBAC** - Role-Based Access Control

## Функциональность

1. **Авторизация пользователей**:
   - Login для User (customer, courier, kitchen_staff, technologist, admin)
   - Login для SuperAdmin
   - Login для Staff (KDS PIN)
   - Refresh tokens
   - Logout

2. **Проверка токенов**:
   - gRPC endpoint для проверки JWT токенов
   - Валидация ролей и прав доступа

3. **Управление сессиями**:
   - Хранение активных сессий в Redis
   - Blacklist токенов при logout

## Технологии

- Go 1.24+
- Gin (HTTP API)
- gRPC
- JWT (github.com/golang-jwt/jwt/v5)
- PostgreSQL (GORM)
- Redis (сессии)

## Структура проекта

```
auth-service/
├── cmd/server/main.go          # Точка входа
├── internal/
│   ├── api/                    # HTTP handlers (только вызовы)
│   ├── grpc/                   # gRPC handlers (только вызовы)
│   ├── services/               # Бизнес-логика
│   ├── models/                 # Модели данных
│   ├── config/                 # Конфигурация
│   ├── database/               # Подключение к БД
│   └── utils/                  # Утилиты
├── proto/                      # gRPC proto файлы
├── Dockerfile                  # Docker образ
└── Makefile                   # Команды для разработки
```

## Генерация proto кода

### Через Docker (рекомендуется):
```bash
make proto
# или
make proto-docker
```

### Через PowerShell скрипт:
```powershell
.\scripts\generate-proto-docker.ps1
```

## Запуск

### Локально:
```bash
go run cmd/server/main.go
```

### Через Docker (из директории server/):
```bash
cd ../server
docker-compose build auth-service
docker-compose up -d auth-service
docker-compose logs -f auth-service
```

## Переменные окружения

```env
# Database (используется та же БД что и основной сервер)
DATABASE_URL=postgres://pizza_admin:pizza_secure_pass_2024@postgres:5432/pizza_db?sslmode=disable

# Redis (используется тот же Redis)
REDIS_URL=redis://redis-master:6379/0
REDIS_SENTINEL_ADDRS=redis-sentinel-1:26379,redis-sentinel-2:26379,redis-sentinel-3:26379
REDIS_MASTER_NAME=mymaster

# JWT
JWT_SECRET=your-secret-key-change-in-production

# Server
PORT=8081
GRPC_PORT=50052
ENV=development
```

## API Endpoints

### HTTP API

- `POST /api/v1/auth/login` - Вход пользователя
- `POST /api/v1/auth/super-admin/login` - Вход SuperAdmin
- `POST /api/v1/auth/refresh` - Обновление токена
- `POST /api/v1/auth/logout` - Выход
- `GET /api/v1/auth/me` - Информация о текущем пользователе

### gRPC API

- `ValidateToken` - Проверка JWT токена
- `GetUserInfo` - Получение информации о пользователе по токену
- `CheckPermission` - Проверка прав доступа

## Интеграция

Auth-service интегрирован в основной `docker-compose.yml` в директории `server/`.
Использует ту же БД (PostgreSQL) и Redis что и основной API сервер.
