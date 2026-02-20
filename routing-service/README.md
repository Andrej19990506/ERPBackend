# Routing Service

Микросервис для маршрутизации заказов на ближайший филиал на основе геопозиции клиента.

## Архитектура

- **Точность**: Использует алгоритмы Haversine и Vincenty для расчета расстояний
- **Производительность**: Кэширование результатов в Redis
- **Надежность**: Обработка ошибок, retry механизмы, мониторинг
- **API**: gRPC и HTTP REST endpoints

## Функциональность

1. Поиск ближайшего филиала по координатам клиента
2. Учет доступности филиала (is_active)
3. Кэширование результатов для оптимизации
4. Метрики и логирование всех операций

## Запуск

```bash
docker-compose up routing-service
```

Сервис будет доступен на порту **8089** (HTTP API).

## API

### HTTP REST

```
POST /api/v1/routing/find-branch
{
  "latitude": 53.9045,
  "longitude": 27.5615
}
```

### gRPC

```protobuf
rpc FindNearestBranch(FindBranchRequest) returns (BranchResponse);
```

