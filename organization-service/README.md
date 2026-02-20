# Organization Service

Микросервис для управления организационной структурой: юридические лица (ИП) и филиалы.

## Архитектура

### Ответственность:
- **CRUD операции** для LegalEntity (ИП) и Branch (филиалы)
- **Валидация данных** (координаты, адреса, ИНН)
- **gRPC API** для получения информации о филиалах (для других сервисов)
- **Кэширование** в Redis для быстрого доступа
- **Источник истины** (Source of Truth) для организационной структуры

### Что НЕ делает:
- ❌ Поиск ближайшего филиала по координатам → это делает `routing-service`
- ❌ Расчет расстояний → это делает `routing-service`
- ❌ Маршрутизация заказов → это делает `routing-service`

## Масштабирование

### Горизонтальное масштабирование:
1. **Stateless сервис** - можно запускать несколько инстансов
2. **Кэширование в Redis** - общий кэш для всех инстансов
3. **Read Replicas** - для чтения можно использовать реплики PostgreSQL
4. **Load Balancer** - распределение нагрузки между инстансами

### Вертикальное масштабирование:
1. **Оптимизация запросов** - индексы на часто используемых полях
2. **Connection Pooling** - пул соединений к БД
3. **Кэширование** - агрессивное кэширование филиалов (редко меняются)

### Стратегия кэширования:
- **Filiалы** - TTL 1 час (данные редко меняются)
- **ИП** - TTL 1 час
- **Invalidation** - при изменении данных сбрасывать кэш

## API

### HTTP REST

#### LegalEntity (ИП):
```
GET    /api/v1/legal-entities                    # Все ИП
GET    /api/v1/legal-entities?with_branches=true # Все ИП с филиалами
GET    /api/v1/legal-entities/:id                # Конкретное ИП
POST   /api/v1/legal-entities                    # Создать ИП
PUT    /api/v1/legal-entities/:id                # Обновить ИП
DELETE /api/v1/legal-entities/:id                # Удалить ИП
```

#### Branch (Филиалы):
```
GET    /api/v1/branches                    # Все филиалы
GET    /api/v1/branches?legal_entity_id=xxx # Филиалы конкретного ИП
GET    /api/v1/branches/:id                # Конкретный филиал
POST   /api/v1/branches                    # Создать филиал
PUT    /api/v1/branches/:id                # Обновить филиал
DELETE /api/v1/branches/:id                # Удалить филиал
```

### gRPC

```protobuf
service OrganizationService {
  rpc GetBranch(GetBranchRequest) returns (BranchResponse);
  rpc GetBranches(GetBranchesRequest) returns (BranchesResponse);
  rpc GetLegalEntity(GetLegalEntityRequest) returns (LegalEntityResponse);
}
```

## Зависимости

- **PostgreSQL** - основное хранилище
- **Redis** - кэширование
- **gRPC** - для других микросервисов

## Порт

- **HTTP**: 8090
- **gRPC**: 50059

