# Routing Service Architecture

## Обзор

Микросервис для маршрутизации заказов на ближайший филиал на основе геопозиции клиента.

## Технологии

- **Go 1.24** - основной язык
- **Gin** - HTTP framework
- **gRPC** - для внутренней коммуникации
- **PostgreSQL** - база данных филиалов
- **Redis** - кэширование результатов
- **Vincenty Algorithm** - точный расчет расстояний (точность 0.1%)

## Архитектура

```
┌─────────────┐
│   Client    │
└──────┬──────┘
       │ HTTP/gRPC
       ▼
┌─────────────────┐
│ Routing Service │
├─────────────────┤
│ 1. Validate     │
│ 2. Check Cache  │
│ 3. Query DB     │
│ 4. Calculate    │
│ 5. Cache Result │
└──────┬──────────┘
       │
       ├──► PostgreSQL (branches)
       └──► Redis (cache)
```

## Алгоритмы

### 1. Haversine Formula
- Точность: ~0.5% для расстояний до 1000км
- Используется как fallback

### 2. Vincenty Formula (основной)
- Точность: ~0.1% для любых расстояний
- Учитывает эллипсоидность Земли
- Используется по умолчанию

## Кэширование

- **TTL**: 5 минут (настраивается)
- **Ключ**: `routing:branch:{lat}:{lon}` (округленные до 4 знаков)
- **Формат**: JSON с branch и distance

## API

### HTTP REST

```
POST /api/v1/routing/find-branch
{
  "latitude": 53.9045,
  "longitude": 27.5615
}

Response:
{
  "branch": { ... },
  "distance": 1234.56  // метры
}
```

### gRPC

```protobuf
rpc FindNearestBranch(FindBranchRequest) returns (BranchResponse);
```

## Надежность

- Валидация координат
- Обработка ошибок БД
- Fallback на Haversine при ошибке Vincenty
- Graceful degradation при недоступности Redis
- Health checks
- Retry механизмы

## Метрики

- Время ответа
- Hit rate кэша
- Количество запросов
- Ошибки

## Тестирование

- Unit тесты для алгоритмов геолокации
- Integration тесты с реальной БД
- E2E тесты через Docker

