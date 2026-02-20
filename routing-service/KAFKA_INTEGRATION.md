# Kafka Integration - Routing Service

## Обзор

Routing-service интегрирован с order-service через Kafka для автоматического определения филиала при создании заказа.

## Архитектура

```
Order Service (CreateOrder)
    ↓
Kafka Topic: "pizza-orders"
    ↓
Routing Service Consumer
    ↓
1. Декодирует protobuf сообщение
2. Извлекает координаты или адрес
3. Геокодирует адрес (если нужно)
4. Находит ближайший филиал
5. Обновляет заказ через HTTP API
```

## Поток данных

1. **Order Service** создает заказ и отправляет в Kafka топик `pizza-orders`
2. **Routing Service** читает сообщение из Kafka
3. Извлекает координаты клиента (если есть) или адрес доставки
4. Геокодирует адрес в координаты (используя Nominatim API)
5. Находит ближайший активный филиал с координатами
6. Обновляет заказ через `PATCH /api/v1/orders/:id/branch`

## Формат сообщения Kafka

Protobuf формат `PizzaOrder`:
- `id` - ID заказа
- `delivery_address` - адрес доставки
- `customer_latitude` / `customer_longitude` - координаты клиента (опционально)
- `is_pickup` - флаг самовывоза
- `branch_id` - ID филиала (обновляется routing-service)

## API Endpoints

### Order Service

**PATCH /api/v1/orders/:id/branch**
```json
{
  "branch_id": "uuid-филиала"
}
```

### Routing Service

**POST /api/v1/routing/find-branch**
```json
{
  "latitude": 53.9045,
  "longitude": 27.5615
}
```

## Конфигурация

### Routing Service Environment Variables

```env
KAFKA_BROKERS=kafka:9092
KAFKA_USERNAME=          # Опционально (для SASL)
KAFKA_PASSWORD=          # Опционально (для SASL)
KAFKA_CA_CERT=           # Опционально (для TLS)
ORDER_SERVICE_URL=http://order-service:8082
```

## Обработка ошибок

- Если координаты не найдены и адрес не указан - заказ пропускается
- Если геокодирование не удалось - заказ пропускается (логируется)
- Если филиал не найден - ошибка логируется, заказ не обновляется
- Если обновление заказа не удалось - ошибка логируется, сообщение не коммитится

## Надежность

- **At-least-once delivery**: Сообщения коммитятся только после успешной обработки
- **Retry механизм**: При ошибке сообщение не коммитится и будет обработано снова
- **Graceful degradation**: Если Kafka недоступен, сервис продолжает работать (HTTP API)

## Мониторинг

Логирование всех операций:
- `📦 Processing order: {id}`
- `📍 Using coordinates from order: lat={lat}, lon={lon}`
- `📍 Geocoded address '{address}' to: lat={lat}, lon={lon}`
- `✅ Found branch {name} (distance: {distance} m) for order {id}`
- `✅ Updated order {id} with branch_id: {branch_id}`

## Тестирование

```bash
# Создать заказ через order-service
curl -X POST http://localhost:8082/api/v1/orders \
  -H "Content-Type: application/json" \
  -d '{
    "items": [{"pizza_name": "Маргарита", "quantity": 1}],
    "delivery_address": "Минск, Вильского 34"
  }'

# Проверить логи routing-service
docker logs zephyrvpn_routing_service
```

