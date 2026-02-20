# Анализ текущего роутинга и авторизации

## 📊 Текущее состояние

### 1. Роутинг
- **Файл**: `internal/api/routes/routes.go`
- **Фреймворк**: Gin
- **Структура**: Все роуты регистрируются в `RegisterRoutes()`
- **Группы роутов**:
  - `/api/v1/health` - health check
  - `/api/v1/auth` - авторизация (только SuperAdmin)
  - `/api/v1/order` - заказы (публичный)
  - `/api/v1/menu` - меню (публичный)
  - `/api/v1/erp/*` - ERP система (без защиты)
  - `/api/v1/admin/*` - админка (без защиты)
  - `/api/v1/branches/*` - филиалы (без защиты)
  - `/api/v1/inventory/*` - инвентарь (без защиты)
  - `/api/v1/production/*` - производство (без защиты)
  - `/api/v1/recipes/*` - рецепты (без защиты)
  - `/api/v1/technologist/*` - технолог (без защиты)
  - `/api/v1/finance/*` - финансы (без защиты)
  - `/api/v1/purchase-orders/*` - заказы на закупку (без защиты)
  - `/api/v1/procurement/*` - планирование закупок (без защиты)
  - `/api/v1/custom-pizza/*` - конструктор пиццы (без защиты)
  - `/api/v1/ws` - WebSocket (без защиты)

### 2. Авторизация
- **Файл**: `internal/api/auth_controller.go`
- **Текущая реализация**:
  - ✅ Только один endpoint: `POST /api/v1/auth/super-admin/login`
  - ✅ Проверка пароля через bcrypt
  - ❌ Простой токен (не JWT): `"super_admin_token_" + adminID + "_" + timestamp`
  - ❌ Нет middleware для проверки токенов
  - ❌ Нет защиты роутов
  - ❌ Нет авторизации для других типов пользователей

### 3. Модели пользователей

#### User (центральная таблица)
- **Роли**: `customer`, `courier`, `kitchen_staff`, `technologist`, `admin`
- **Статусы**: `active`, `inactive`, `suspended`
- **Связи**: `Staff`, `Customer`

#### Staff (профиль сотрудника)
- **Должности**: `Cook`, `Courier`, `Manager`, `Technologist`, `Admin`, `SuperAdmin`
- **Статусы**: `Active`, `Reserve`, `Blacklisted`
- **KDS PIN**: быстрый вход для кухни

#### SuperAdmin (отдельная таблица)
- **Username/Password**: отдельная авторизация
- **LegalEntityID**: привязка к ИП

#### Role (таблица должностей)
- **Должности**: Cook, Courier, Admin, Manager, Technologist, SuperAdmin

### 4. Проблемы

#### ❌ Отсутствует:
1. **JWT токены** - используется простой строковый токен
2. **Middleware авторизации** - нет проверки токенов
3. **RBAC (Role-Based Access Control)** - нет проверки ролей на уровне роутов
4. **Защита роутов** - все роуты публичные (кроме SuperAdmin login)
5. **Авторизация для разных типов пользователей**:
   - Нет login для User (customer, courier, kitchen_staff, etc.)
   - Нет login для Staff (KDS PIN уже есть, но нет полноценной авторизации)
6. **Refresh tokens** - нет механизма обновления токенов
7. **Logout** - нет endpoint для выхода

#### ⚠️ Частично реализовано:
1. **KDS PIN авторизация** - есть в `StaffController.PinCodeAuth()`, но только для KDS
2. **Session tokens** - хранятся в Redis, но только для KDS

## 🎯 План реализации микросервиса авторизации

### Этап 1: Базовая инфраструктура
1. ✅ Создать структуру `internal/middleware/auth.go`
2. ✅ Добавить JWT библиотеку (github.com/golang-jwt/jwt/v5)
3. ✅ Создать JWT middleware для проверки токенов
4. ✅ Создать RBAC middleware для проверки ролей

### Этап 2: Обновление AuthController
1. ✅ Реализовать JWT генерацию токенов
2. ✅ Добавить login endpoints для всех типов пользователей:
   - `POST /api/v1/auth/login` - универсальный login (User)
   - `POST /api/v1/auth/super-admin/login` - SuperAdmin login (уже есть)
   - `POST /api/v1/auth/staff/pin-auth` - Staff PIN auth (уже есть, но улучшить)
3. ✅ Добавить refresh token endpoint
4. ✅ Добавить logout endpoint

### Этап 3: Защита роутов
1. ✅ Применить middleware к группам роутов
2. ✅ Настроить RBAC для каждой группы:
   - `/api/v1/erp/*` - только `admin`, `technologist`, `kitchen_staff`
   - `/api/v1/admin/*` - только `admin`, `super_admin`
   - `/api/v1/technologist/*` - только `technologist`, `admin`
   - `/api/v1/finance/*` - только `admin`, `manager`
   - и т.д.

### Этап 4: Микросервис (опционально)
1. Вынести auth в отдельный сервис
2. gRPC API для проверки токенов
3. Централизованное управление сессиями

## 📝 Текущие зависимости

- `golang.org/x/crypto` - bcrypt (уже есть)
- Нужно добавить: `github.com/golang-jwt/jwt/v5` - для JWT

## 🔐 Роли и доступы

### User Roles (User.Role)
- `customer` - клиент, может заказывать пиццу
- `courier` - курьер, может видеть заказы на доставку
- `kitchen_staff` - персонал кухни, может видеть заказы в KDS
- `technologist` - технолог, может управлять рецептами
- `admin` - администратор, полный доступ к ERP

### Staff Roles (Staff.RoleName)
- `Cook` - повар
- `Courier` - курьер
- `Manager` - менеджер
- `Technologist` - технолог
- `Admin` - администратор
- `SuperAdmin` - супер-администратор

### SuperAdmin
- Отдельная таблица, не связана с User
- Полный доступ ко всем функциям

