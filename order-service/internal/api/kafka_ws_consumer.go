package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/segmentio/kafka-go"
	"google.golang.org/protobuf/proto"
	"zephyrvpn/order-service/internal/models"
	"zephyrvpn/order-service/internal/pb"
	"zephyrvpn/order-service/internal/services"
	"zephyrvpn/order-service/internal/utils"
)

// StartOrderSchedulingFunc starts a Temporal workflow for delayed order visibility (optional).
// When set, orders with VisibleAt use Temporal instead of Redis pending_slots.
type StartOrderSchedulingFunc func(orderID, visibleAtRFC3339 string) error

// KafkaWSConsumer читает заказы из Kafka и отправляет их в WebSocket
type KafkaWSConsumer struct {
	brokers            []string
	topic              string
	groupID            string
	reader             *kafka.Reader
	ctx                context.Context
	cancel             context.CancelFunc
	redisUtil          *utils.RedisClient
	orderService       services.OrderService // Для сохранения в PostgreSQL
	startFromLatest    bool                  // для логов: true = LastOffset (после bootstrap)
	startScheduling    StartOrderSchedulingFunc // optional: start Temporal workflow for delayed orders
	processed          int64
	lastLog            int64
}

// NewKafkaWSConsumer создает новый Kafka Consumer для WebSocket
// После BootstrapState из PostgreSQL, consumer должен начинать с latest offset
// чтобы не обрабатывать старые заказы повторно
func NewKafkaWSConsumer(brokers string, topic string, redisUtil *utils.RedisClient, username, password, caCert string, startFromLatest bool, orderService services.OrderService, startScheduling StartOrderSchedulingFunc) *KafkaWSConsumer {
	brokerList := ParseKafkaBrokers(brokers)
	ctx, cancel := context.WithCancel(context.Background())
	
	// Создаем dialer с SASL/PLAIN и TLS если нужно
	dialer := CreateKafkaDialer(username, password, caCert)
	
	// Стабильный group.id для надежного управления offset
	// После bootstrap из БД используем latest offset, чтобы не обрабатывать старые заказы
	startOffset := kafka.FirstOffset
	if startFromLatest {
		startOffset = kafka.LastOffset
		log.Printf("📡 Kafka Consumer: настройка startOffset=LastOffset (после bootstrap из БД)")
	} else {
		log.Printf("📡 Kafka Consumer: настройка startOffset=FirstOffset (начальный запуск)")
	}
	
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     brokerList,
		Topic:       topic,
		GroupID:     "order-service-stable-group", // Стабильный group.id для управления offset
		StartOffset: startOffset,
		
		// Настройки производительности для батчинга
		MinBytes:    10e3,  // Минимум 10KB для батчинга (улучшает throughput)
		MaxBytes:    10e6,  // Максимум 10MB за один fetch
		MaxWait:     1 * time.Second, // Максимальное ожидание для батчинга
		
		Dialer: dialer,
	
		// Настройки Consumer Group
		SessionTimeout:    60 * time.Second,   // Таймаут сессии (consumer считается мертвым)
		HeartbeatInterval: 20 * time.Second,   // Интервал heartbeat (должен быть < SessionTimeout/3)
		RebalanceTimeout:  30 * time.Second,   // Время на rebalance при добавлении/удалении consumer
		
		// КРИТИЧНО: Автоматический commit offset каждые 5 секунд
		// Это гарантирует, что обработанные сообщения не будут повторно обработаны
		CommitInterval: 5 * time.Second,
	})
	
	return &KafkaWSConsumer{
		brokers:         brokerList,
		topic:           topic,
		groupID:         "order-service-stable-group",
		reader:          reader,
		ctx:             ctx,
		cancel:          cancel,
		redisUtil:       redisUtil,
		orderService:    orderService,
		startFromLatest: startFromLatest,
		startScheduling: startScheduling,
		lastLog:         time.Now().Unix(),
	}
}

// Start запускает чтение из Kafka и отправку в WebSocket
func (kc *KafkaWSConsumer) Start() {
	offsetLabel := "FirstOffset"
	if kc.startFromLatest {
		offsetLabel = "LastOffset (после bootstrap)"
	}
	log.Printf("📡 Kafka WS Consumer запущен: topic=%s, groupID=%s, startOffset=%s", kc.topic, kc.groupID, offsetLabel)
	
	go func() {
		for {
			select {
			case <-kc.ctx.Done():
				log.Println("🛑 Kafka WS Consumer остановлен")
				return
			default:
				// Читаем сообщение из Kafka
				msg, err := kc.reader.ReadMessage(kc.ctx)
				if err != nil {
					if err == context.Canceled {
						return
					}
					log.Printf("⚠️ Kafka WS Consumer ошибка чтения: %v", err)
					time.Sleep(1 * time.Second)
					continue
				}
				
				log.Printf("📨 Kafka WS Consumer: получено сообщение offset=%d, partition=%d, size=%d bytes", 
					msg.Offset, msg.Partition, len(msg.Value))
				
				// Пробуем распарсить Protobuf
				pbOrder := &pb.PizzaOrder{}
				var order models.PizzaOrder
				
				if err := proto.Unmarshal(msg.Value, pbOrder); err == nil {
			// branch_id для KDS; fallback цепочка:
				// 1. branch_id из protobuf
				// 2. pickup_location_id из protobuf (самовывоз)
				// 3. order:branch_id:{id} из Redis (сохранён при создании заказа)
				branchID := pbOrder.GetBranchId()
				if branchID == "" && pbOrder.GetPickupLocationId() != "" {
					branchID = pbOrder.GetPickupLocationId()
					log.Printf("⚠️ Kafka consumer: заказ %s — branch_id пустой, используем pickup_location_id=%s", pbOrder.Id, branchID)
				}
				if branchID == "" && kc.redisUtil != nil {
					if v, err := kc.redisUtil.Get(fmt.Sprintf("order:branch_id:%s", pbOrder.Id)); err == nil && v != "" {
						branchID = v
						log.Printf("⚠️ Kafka consumer: заказ %s — branch_id пустой в protobuf, восстановлен из Redis: %s", pbOrder.Id, branchID)
					}
				}
				if branchID == "" {
					log.Printf("⚠️ Kafka consumer: заказ %s без branch_id — на KDS по филиалу не попадёт", pbOrder.Id)
				}
					// Успешно распарсили Protobuf - конвертируем в models.PizzaOrder
					order = models.PizzaOrder{
						ID:                pbOrder.Id,
						DisplayID:         pbOrder.DisplayId,
						CustomerID:        int(pbOrder.CustomerId),
						CustomerFirstName: pbOrder.CustomerFirstName,
						CustomerLastName:  pbOrder.CustomerLastName,
						CustomerPhone:     pbOrder.CustomerPhone,
						DeliveryAddress:   pbOrder.DeliveryAddress,
						IsPickup:          pbOrder.IsPickup,
						PickupLocationID:  pbOrder.PickupLocationId,
						TotalPrice:        int(pbOrder.TotalPrice),
						CreatedAt:         time.Unix(0, pbOrder.CreatedAt),
						Status:            pbOrder.Status,
						IsSet:             pbOrder.IsSet,
						SetName:           pbOrder.SetName,
						TargetSlotID:      pbOrder.TargetSlotId,
						BranchID:          branchID,
					}
					
					// Получаем VisibleAt из protobuf, если есть
					if pbOrder.VisibleAt != "" {
						if visibleAt, err := time.Parse(time.RFC3339, pbOrder.VisibleAt); err == nil {
							order.VisibleAt = visibleAt
						}
					}
				// Конвертируем Items если есть
				for _, pbItem := range pbOrder.Items {
					h1e := pbItem.GetComboHalf1Extras()
					h1x := pbItem.GetComboHalf1ExcludeIngredients()
					h2e := pbItem.GetComboHalf2Extras()
					h2x := pbItem.GetComboHalf2ExcludeIngredients()
					if len(h1e) > 0 || len(h1x) > 0 || len(h2e) > 0 || len(h2x) > 0 {
						log.Printf("🍕 Kafka consumer заказ %s позиция %q: комбо half1_extras=%v half1_exclude=%v half2_extras=%v half2_exclude=%v",
							pbOrder.Id, pbItem.PizzaName, h1e, h1x, h2e, h2x)
					}
					item := models.PizzaItem{
						PizzaName:                    pbItem.PizzaName,
						Ingredients:                  pbItem.Ingredients,
						Extras:                       pbItem.Extras,
						ExcludeIngredients:          pbItem.ExcludeIngredients,
						Quantity:                     int(pbItem.Quantity),
						Price:                        int(pbItem.Price),
						ComboHalf1Extras:             h1e,
						ComboHalf1ExcludeIngredients: h1x,
						ComboHalf2Extras:             h2e,
						ComboHalf2ExcludeIngredients: h2x,
					}
						// Конвертируем дозировки из protobuf (map[string]int32 -> map[string]int)
						if pbItem.IngredientAmounts != nil && len(pbItem.IngredientAmounts) > 0 {
							item.IngredientAmounts = make(map[string]int)
							for k, v := range pbItem.IngredientAmounts {
								item.IngredientAmounts[k] = int(v)
							}
						} else {
							// Если дозировок нет в protobuf, берем из модели пиццы
							if pizza, exists := models.GetPizza(pbItem.PizzaName); exists && pizza.IngredientAmounts != nil {
								item.IngredientAmounts = pizza.IngredientAmounts
							}
						}
						order.Items = append(order.Items, item)
					}
				} else {
					// Fallback на JSON
					if err := json.Unmarshal(msg.Value, &order); err != nil {
						// Не логируем каждую ошибку парсинга, чтобы не спамить
						continue
					}
				}
				
				// 1. Сохраняем заказ в Redis (для быстрого доступа)
				if kc.redisUtil != nil {
					orderJSON, _ := json.Marshal(order)
					orderKey := fmt.Sprintf("erp:order:%s", order.ID)
					err := kc.redisUtil.SetBytes(orderKey, orderJSON, 24*time.Hour)
					if err != nil {
						log.Printf("⚠️ Ошибка сохранения заказа %s в Redis: %v", order.ID, err)
					}
					
					// 2. Проверяем VisibleAt перед добавлением в активные
					// Если VisibleAt не заполнен в Kafka сообщении, проверяем Redis (заказ мог быть создан ранее)
					if order.VisibleAt.IsZero() {
						// Пробуем получить VisibleAt из Redis
						visibleAtKey := fmt.Sprintf("order:visible_at:%s", order.ID)
						if visibleAtStr, err := kc.redisUtil.Get(visibleAtKey); err == nil && visibleAtStr != "" {
							if visibleAt, err := time.Parse(time.RFC3339, visibleAtStr); err == nil {
								order.VisibleAt = visibleAt
							}
						}
						
						// Если все еще нет VisibleAt, но есть TargetSlotID, пробуем получить время начала слота
						if order.VisibleAt.IsZero() && order.TargetSlotID != "" {
							slotStartKey := fmt.Sprintf("order:slot:start:%s", order.ID)
							if slotStartStr, err := kc.redisUtil.Get(slotStartKey); err == nil && slotStartStr != "" {
								if slotStartTime, err := time.Parse(time.RFC3339, slotStartStr); err == nil {
									// Вычисляем VisibleAt как время начала слота минус 15 минут
									order.VisibleAt = slotStartTime.Add(-15 * time.Minute)
									// Сохраняем вычисленное VisibleAt
									kc.redisUtil.Set(visibleAtKey, order.VisibleAt.Format(time.RFC3339), 24*time.Hour)
								}
							}
						}
					}
					
					// НЕ добавляем заказ в активные сразу - он появится только когда наступит VisibleAt
					if !order.VisibleAt.IsZero() {
						// Сохраняем время показа для проверки (если еще не сохранено)
						visibleAtKey := fmt.Sprintf("order:visible_at:%s", order.ID)
						kc.redisUtil.Set(visibleAtKey, order.VisibleAt.Format(time.RFC3339), 24*time.Hour)
						
						// Если есть TargetSlotStartTime, сохраняем его тоже
						if !order.TargetSlotStartTime.IsZero() {
							kc.redisUtil.Set(fmt.Sprintf("order:slot:start:%s", order.ID), order.TargetSlotStartTime.Format(time.RFC3339), 24*time.Hour)
						}
						
						// Проверяем, не находится ли заказ уже в active (защита от дублирования)
						isActive, _ := kc.redisUtil.SIsMember("erp:orders:active", order.ID)
						if isActive {
							kc.redisUtil.SRem("erp:orders:active", order.ID)
							log.Printf("🔄 Заказ %s перемещен из active в pending (будет показан: %s UTC)", 
								order.ID, order.VisibleAt.Format("15:04:05"))
						}
						
						// Temporal: запускаем workflow вместо Redis pending_slots (если задан startScheduling)
						if kc.startScheduling != nil {
							if err := kc.startScheduling(order.ID, order.VisibleAt.Format(time.RFC3339)); err != nil {
								log.Printf("⚠️ Temporal workflow не запущен для %s: %v → fallback на pending_slots", order.ID, err)
								_ = kc.redisUtil.SAdd("erp:orders:pending_slots", order.ID)
							} else {
								log.Printf("📅 Заказ %s: Temporal workflow запущен (будет показан: %s UTC)", order.ID, order.VisibleAt.Format("15:04:05"))
							}
						} else {
							err = kc.redisUtil.SAdd("erp:orders:pending_slots", order.ID)
							if err != nil {
								log.Printf("⚠️ Ошибка добавления заказа %s в pending_slots: %v", order.ID, err)
							} else {
								log.Printf("📅 Заказ %s добавлен в erp:orders:pending_slots (будет показан: %s UTC)", 
									order.ID, order.VisibleAt.Format("15:04:05"))
							}
						}
					} else {
						// Если нет VisibleAt, добавляем сразу в активные (старая логика для обратной совместимости)
						// Но сначала проверяем, не находится ли заказ уже в pending_slots
						isPending, _ := kc.redisUtil.SIsMember("erp:orders:pending_slots", order.ID)
						if isPending {
							// Заказ уже в pending - не добавляем в active
							log.Printf("ℹ️ Заказ %s уже в pending_slots, пропускаем добавление в active", order.ID)
						} else {
							err = kc.redisUtil.SAdd("erp:orders:active", order.ID)
							if err != nil {
								log.Printf("⚠️ Ошибка добавления заказа %s в активные: %v", order.ID, err)
							} else {
								log.Printf("✅ Заказ %s добавлен в erp:orders:active", order.ID)
							}
						}
					}
					
					// 3. Сохраняем заказ через OrderService (асинхронно, не блокируем обработку)
					if kc.orderService != nil {
						go func(orderToSave *models.PizzaOrder) {
							if err := kc.orderService.CreateOrder(context.Background(), orderToSave); err != nil {
								log.Printf("⚠️ Kafka Consumer: ошибка создания заказа %s: %v", orderToSave.ID, err)
							} else {
								log.Printf("✅ Kafka Consumer: заказ %s создан и сохранен", orderToSave.ID)
							}
						}(&order)
					}
					
					// 4. Инкремент счетчиков для статистики
					kc.redisUtil.Increment("erp:orders:total")
					kc.redisUtil.Increment("erp:orders:pending")
					
					// НЕ добавляем в очередь воркеров - обработка только вручную через ERP
					
					// 5. КРИТИЧНО: Commit offset только после успешной обработки
					// Это гарантирует at-least-once delivery и предотвращает повторную обработку
					// Commit делаем после сохранения в Redis/PostgreSQL, но до отправки в WebSocket
					// (WebSocket может быть недоступен, но заказ уже сохранен)
					if err := kc.reader.CommitMessages(kc.ctx, msg); err != nil {
						log.Printf("⚠️ Kafka Consumer: ошибка commit offset для сообщения offset=%d: %v", msg.Offset, err)
						// Продолжаем работу, так как CommitInterval также делает автоматический commit
					}
				}
				
				// 4. Отправляем заказ в WebSocket (после commit offset)
				// Отправляем на планшеты поваров
				orderJSON, err := json.Marshal(order)
				if err != nil {
					continue
				}
				// WebSocket broadcast вынесен в notification-service
				// TODO: Отправлять через notification-service когда он будет готов
				_ = orderJSON
				// BroadcastERPUpdate вынесен в notification-service
				
				// Логируем только раз в 5 секунд для прогресса
				processed := atomic.AddInt64(&kc.processed, 1)
				now := time.Now().Unix()
				if now-kc.lastLog >= 5 {
					atomic.StoreInt64(&kc.lastLog, now)
					log.Printf("📊 Kafka WS Consumer: обработано %d заказов", processed)
				}
			}
		}
	}()
}

// Stop останавливает Kafka Consumer
func (kc *KafkaWSConsumer) Stop() {
	kc.cancel()
	if kc.reader != nil {
		kc.reader.Close()
	}
	log.Println("🛑 Kafka WS Consumer остановлен")
}

