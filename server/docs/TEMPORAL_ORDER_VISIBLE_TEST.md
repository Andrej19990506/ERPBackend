# Проверка: заказ → Redis → Temporal → visible_at → планшет по WebSocket

## Цепочка

1. **gRPC CreateOrder** → Redis (protobuf), Kafka `pizza-orders`
2. **Kafka consumer** → Redis перезаписывает JSON, запускает **Temporal** `StartOrderSchedulingWorkflow(orderID, visibleAt)`
3. **Temporal** спит до `visible_at` → **ActivateOrder** (pending_slots → active) → **BroadcastKDS** (публикация в Redis `kds:broadcast`)
4. **API** подписан на `kds:broadcast` → `GlobalHub.BroadcastMessage` → планшеты по WebSocket получают заказ

## Чеклист перед тестом

- [ ] Postgres, Redis, Kafka, Temporal (и temporal-postgres) запущены
- [ ] API запущен (тот же процесс поднимает Temporal worker и Kafka consumer)
- [ ] В логах API есть: `Temporal worker запущен`, `Kafka WS Consumer запущен`, `KDS broadcast subscriber: подписка на канал kds:broadcast`
- [ ] Планшет/клиент подключён к WebSocket (KDS)

## Как тестировать

1. Создать заказ через gRPC (или через приложение, которое дергает gRPC) с **visible_at через 1–2 минуты** (чтобы не ждать долго).

2. В логах API ожидаемо:
   - `gRPC: заказ <id> записан в топик pizza-orders`
   - `Заказ <id> сохранен в PostgreSQL`
   - Потом от Kafka: `Заказ <id>: Temporal workflow запущен (будет показан: HH:MM:SS UTC)`

3. До наступления `visible_at` заказ **не** в `erp:orders:active`, он в `erp:orders:pending_slots`.

4. В момент `visible_at` в логах:
   - `Temporal ActivateOrder: заказ <id> добавлен в erp:orders:active`
   - `Temporal BroadcastKDS: заказ <id> отправлен в канал kds:broadcast`

5. На планшете в этот момент должно прийти обновление по WebSocket (новый заказ на кухню).

## Быстрый тест visible_at «через минуту»

При создании заказа выставить `visible_at = now + 1 min`. Подключить планшет к WS, создать заказ, через минуту проверить логи и появление заказа на планшете.

## Если заказ не приходит на планшет

- Убедиться, что подписчик KDS запущен: в логах при старте есть `KDS broadcast subscriber: подписка на канал kds:broadcast`.
- Проверить Redis: в момент visible_at ключ `erp:order:<id>` должен быть в JSON (Kafka consumer уже перезаписал после gRPC).
- Temporal UI (http://localhost:8088): найти workflow по ID заказа, убедиться что Completed без ошибок.



