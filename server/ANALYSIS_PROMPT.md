# Промпт для анализа проблем KDS (Kitchen Display System)

## Проблема
Заказы не отображаются ни на одной станции KDS. Ранее были проблемы с белыми контейнерами, неправильным распределением заказов по станциям, и преждевременным показом заказов.

## Ключевые сервисы и методы для анализа

### 1. `internal/services/station_assignment_service.go`
- **`AssignOrderToStations(order *models.PizzaOrder)`** - создает маппинг заказа на станции при создании заказа
  - Проверяет наличие Recipe для каждой позиции
  - Берет StationIDs из Recipe
  - Создает OrderStationMapping с ItemStatuses
- **`GetOrderForStation(order *models.PizzaOrder, stationID string)`** - фильтрует заказ для конкретной станции
  - Проверяет capabilities станции (view_composition, view_oven_queue, order_assembly)
  - Фильтрует позиции по StationID и CurrentStationIndex
  - Возвращает nil если заказ не виден для станции
- **`UpdateItemStatus(orderID, itemIndex, newStatus, stationID)`** - обновляет статус позиции и переводит на следующую станцию
- **`EnsureOrderStationMapping(order *models.PizzaOrder)`** - создает маппинг для старых заказов без маппинга

### 2. `internal/api/stations_controller.go`
- **`GetStationQueue(c *gin.Context)`** - GET `/api/v1/erp/stations/:id/queue`
  - Получает ID из `erp:orders:active` (Redis set)
  - Фильтрует по VisibleAt
  - Вызывает `GetOrderForStation` для каждого заказа
  - Возвращает заказы с маппингом

### 3. `internal/api/erp_controller.go`
- **`GetOrdersBatch(c *gin.Context)`** - GET `/api/v1/erp/orders/batch`
  - Получает ID из `erp:orders:active`
  - Если указан `station_id`, вызывает `GetOrderForStation`
  - Используется для начальной загрузки данных в KDS

## Ключевые точки проверки

1. **Создание маппинга**: Проверить, вызывается ли `AssignOrderToStations` при создании/активации заказа
2. **Валидность маппинга**: Проверить, что все `item_index` в пределах `order.Items`, и все позиции имеют `pizzaName`
3. **Фильтрация по станциям**: Проверить логику в `GetOrderForStation` - почему заказы не видны ни на одной станции
4. **Redis данные**: Проверить наличие ключей `erp:order:{id}:stations` в Redis
5. **VisibleAt фильтрация**: Проверить, что заказы не фильтруются преждевременно по VisibleAt

## Что проверить в логах

- Вызывается ли `AssignOrderToStations` при создании заказа?
- Создается ли маппинг в Redis (`erp:order:{id}:stations`)?
- Что возвращает `GetOrderForStation` для каждой станции?
- Сколько заказов в `erp:orders:active`?
- Есть ли ошибки при парсинге StationIDs из Recipe?

## Запрос к AI

Проанализируй код сервисов распределения заказов по станциям. Проверь:
1. Почему заказы не отображаются ни на одной станции
2. Правильно ли создается маппинг при создании заказа
3. Корректна ли логика фильтрации в `GetOrderForStation`
4. Есть ли проблемы с валидацией данных (item_index, pizzaName, StationIDs)
5. Правильно ли работает `EnsureOrderStationMapping` для старых заказов

Предложи конкретные исправления с минимальными изменениями кода.

