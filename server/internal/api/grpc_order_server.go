package api

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/pb"
	"zephyrvpn/server/internal/services"
	"zephyrvpn/server/internal/utils"
)

type OrderGRPCServer struct {
	pb.UnimplementedOrderServiceServer
	redisUtil            *utils.RedisClient
	slotService          *services.SlotService
	orderService         *services.OrderService
	kafkaWriter          *kafka.Writer
	kafkaSentCount       int64
	gormDB               *gorm.DB
	stockService         *services.StockService
	stationAssignService *services.StationAssignmentService
	notificationProducer *KitchenNotificationProducer
}

func NewOrderGRPCServer(redisUtil *utils.RedisClient, kafkaBrokers string, db interface{}, openHour, openMin, closeHour, closeMin int, username, password, caCert string, orderService *services.OrderService, stockService *services.StockService, stationAssignService *services.StationAssignmentService, notificationProducer *KitchenNotificationProducer) *OrderGRPCServer {
	var kafkaWriter *kafka.Writer
	if kafkaBrokers != "" {
		brokers := ParseKafkaBrokers(kafkaBrokers)
		bootstrapAddr := brokers[0]
		// Все соединения — только на bootstrap. В Docker брокер отдаёт leader=localhost:9092,
		// и контейнер api тогда стучится в себя; привязка к bootstrap это исправляет.
		kafkaWriter = &kafka.Writer{
			Addr:                   kafka.TCP(bootstrapAddr),
			Topic:                  "pizza-orders",
			Balancer:               &kafka.LeastBytes{},
			Async:                  true,
			AllowAutoTopicCreation: true, // не кэшировать битые метаданные при старте до готовности Kafka
		}
		log.Printf("✅ Kafka producer (pizza-orders) подключен к %s", bootstrapAddr)
	} else {
		log.Println("⚠️ Kafka producer НЕ создан: KAFKA_BROKERS не установлен")
	}

	var gormDB *gorm.DB
	if db != nil {
		if gdb, ok := db.(*gorm.DB); ok {
			gormDB = gdb
		}
	}
	slotService := services.NewSlotService(redisUtil, gormDB, openHour, openMin, closeHour, closeMin)
	return &OrderGRPCServer{
		redisUtil:            redisUtil,
		slotService:          slotService,
		orderService:         orderService,
		kafkaWriter:          kafkaWriter,
		gormDB:               gormDB,
		stockService:         stockService,
		stationAssignService: stationAssignService,
		notificationProducer: notificationProducer,
	}
}

// Close закрывает Kafka writer
func (s *OrderGRPCServer) Close() error {
	if s.kafkaWriter != nil {
		return s.kafkaWriter.Close()
	}
	return nil
}

func (s *OrderGRPCServer) CreateOrder(ctx context.Context, req *pb.PizzaOrderRequest) (*pb.OrderResponse, error) {
	// 1. Конвертируем gRPC запрос в Protobuf заказ (БЕЗ JSON Marshal - это ключевая оптимизация!)
	fullID := uuid.New().String()
	// Извлекаем только цифры из UUID и берем последние 4
	re := regexp.MustCompile(`\d+`)
	digits := re.FindAllString(fullID, -1)
	digitsOnly := strings.Join(digits, "")
	if len(digitsOnly) < 4 {
		digitsOnly = "0000" // Fallback если цифр мало
	}
	displayID := digitsOnly[len(digitsOnly)-4:] // Последние 4 цифры
	now := time.Now()

	// Конвертируем Items из запроса
	var pbItems []*pb.PizzaItem
	totalPrice := int64(0)
	isSet := false
	setName := ""

	// 1. Проверяем, не заказал ли юзер СЕТ
	if set, ok := models.GetSet(req.PizzaName); ok {
		isSet = true
		setName = set.Name
		totalPrice = int64(set.Price)

		// Разбираем сет на отдельные пиццы для поваров
		for _, pName := range set.Pizzas {
			if recipe, ok := models.GetPizza(pName); ok {
				// Конвертируем дозировки ингредиентов из модели пиццы
				var ingredientAmounts map[string]int32
				if recipe.IngredientAmounts != nil {
					ingredientAmounts = make(map[string]int32)
					for k, v := range recipe.IngredientAmounts {
						ingredientAmounts[k] = int32(v)
					}
				}

				pbItems = append(pbItems, &pb.PizzaItem{
					PizzaName:         recipe.Name,
					Ingredients:       recipe.Ingredients,
					IngredientAmounts: ingredientAmounts,
					Quantity:          1, // В сете обычно по одной
					Price:             0, // Цена уже в TotalPrice сета
					SetName:           set.Name,
					IsSetItem:         true, // ВОТ ЭТОТ ФЛАГ РЕШАЕТ!
				})
			}
		}
	} else if req.PizzaName != "" {
		// 2. Если это просто одиночная пицца
		// Вычисляем цену ОДНОЙ пиццы из меню (БЕЗ умножения на quantity)
		pizzaPricePerUnit := int64(500) // Базовая цена по умолчанию
		if pizza, exists := models.GetPizza(req.PizzaName); exists {
			pizzaPricePerUnit = int64(pizza.Price)
		}

		// Вычисляем стоимость допов (тоже за единицу)
		extrasPricePerUnit := int64(0)
		for _, extraName := range req.Extras {
			if extra, exists := models.GetExtra(extraName); exists {
				extrasPricePerUnit += int64(extra.Price)
			}
		}

		// Общая цена за единицу (пицца + допы)
		itemPricePerUnit := pizzaPricePerUnit + extrasPricePerUnit

		// Получаем количество
		quantity := int32(1)
		if req.Quantity > 0 {
			quantity = req.Quantity
		}

		// ВАЖНО: totalPrice = цена за единицу * количество
		totalPrice = itemPricePerUnit * int64(quantity)

		// Получаем ингредиенты из меню или из запроса
		ingredients := req.Ingredients
		if len(ingredients) == 0 {
			if pizza, exists := models.GetPizza(req.PizzaName); exists {
				ingredients = pizza.Ingredients
			}
		}

		// Конвертируем цену ЗА ЕДИНИЦУ в int32 для protobuf
		// ВАЖНО: В PizzaItem.Price должна быть цена ЗА ОДНУ пиццу, а не общая!
		itemPricePerUnitInt32 := int32(itemPricePerUnit)
		if itemPricePerUnit > int64(^uint32(0)>>1) { // Проверка на переполнение
			itemPricePerUnitInt32 = int32(^uint32(0) >> 1) // Максимальное значение int32
		}

		// Берем дозировки ингредиентов из модели пиццы
		var ingredientAmounts map[string]int32
		if pizza, exists := models.GetPizza(req.PizzaName); exists && pizza.IngredientAmounts != nil {
			// Конвертируем map[string]int в map[string]int32 для protobuf
			ingredientAmounts = make(map[string]int32)
			for k, v := range pizza.IngredientAmounts {
				ingredientAmounts[k] = int32(v)
			}
		}

		pbItems = append(pbItems, &pb.PizzaItem{
			PizzaName:         req.PizzaName,
			Quantity:          quantity,
			Price:             itemPricePerUnitInt32, // Цена ЗА ОДНУ пиццу, не общая!
			Ingredients:       ingredients,
			IngredientAmounts: ingredientAmounts,
			Extras:            req.Extras,
			IsSetItem:         false,
		})
	}

	// Конвертируем totalPrice в int32 для protobuf
	totalPriceInt32 := int32(totalPrice)
	if totalPrice > int64(^uint32(0)>>1) { // Проверка на переполнение
		totalPriceInt32 = int32(^uint32(0) >> 1) // Максимальное значение int32
	}

	// Рассчитываем скидку (для gRPC пока нет скидок, но оставляем структуру)
	discountAmount := int32(0)
	discountPercent := int32(0)
	// TODO: добавить поддержку скидок в gRPC запросе

	// Итоговая цена: товары + доставка - скидка (для gRPC доставка = 0)
	finalPrice := totalPriceInt32 - discountAmount

	// 🎯 Capacity-Based Slot Scheduling: назначаем слот ПЕРЕД созданием заказа
	// Считаем общее количество элементов (пицц) в заказе
	itemsCount := 0
	for _, item := range pbItems {
		itemsCount += int(item.Quantity)
	}

	slotID, slotStartTime, visibleAt, err := s.slotService.AssignSlot(fullID, int(finalPrice), itemsCount)
	if err != nil {
		// Если не удалось назначить слот, возвращаем ошибку
		log.Printf("❌ OrderGRPCServer: не удалось назначить слот для заказа %s: %v", fullID, err)
		return nil, fmt.Errorf("не удалось назначить временной слот для заказа: %w", err)
	}

	// Создаем Protobuf заказ напрямую
	pbOrder := &pb.PizzaOrder{
		Id:                fullID,
		DisplayId:         displayID,
		CustomerId:        req.CustomerId,
		CreatedAt:         now.UnixNano(),
		Status:            "pending",
		TotalPrice:        totalPriceInt32, // Цена товаров без доставки
		DiscountAmount:    discountAmount,
		DiscountPercent:   discountPercent,
		FinalPrice:        finalPrice, // Итоговая цена: товары + доставка - скидка
		Items:             pbItems,    // ✅ Добавляем Items!
		IsSet:             isSet,
		SetName:           setName,
		TargetSlotId:      slotID,                         // 🎯 Сохраняем ID слота в заказе
		VisibleAt:         visibleAt.Format(time.RFC3339), // 🎯 Сохраняем время показа заказа
		CustomerFirstName: req.CustomerFirstName,
		CustomerLastName:  req.CustomerLastName,
		CustomerPhone:     req.CustomerPhone,
		DeliveryAddress:   req.DeliveryAddress,
		IsPickup:          req.IsPickup,
		PickupLocationId:  req.PickupLocationId,
		BranchId:          req.GetBranchId(),
	}

	// 2. Сериализуем в Protobuf (быстрее JSON в 2-3 раза!)
	orderBytes, err := proto.Marshal(pbOrder)
	if err != nil {
		log.Printf("⚠️ Protobuf Marshal error: %v", err)
		return nil, err
	}

	// 3. Пуляем в Redis через Pipeline (БЕЗ JSON Marshal - экономия CPU!)
	pipe := s.redisUtil.Pipeline()
	redisCtx := s.redisUtil.Context()

	// Накидываем команды в пачку (они еще не ушли в сеть!)
	// Используем SetBytes для бинарных данных Protobuf
	pipe.Set(redisCtx, fmt.Sprintf("erp:order:%s", fullID), orderBytes, 24*time.Hour)
	// Сохраняем время начала слота отдельно (для фильтрации заказов по времени)
	if !slotStartTime.IsZero() {
		pipe.Set(redisCtx, fmt.Sprintf("order:slot:start:%s", fullID), slotStartTime.Format(time.RFC3339), 24*time.Hour)
	}
	pipe.LPush(redisCtx, "kitchen:orders:queue", fullID)
	pipe.Incr(redisCtx, "orders:total")
	pipe.Incr(redisCtx, "erp:orders:pending")

	// Отправляем ВСЁ ОДНИМ выстрелом (экономия сетевых вызовов!)
	_, err = pipe.Exec(redisCtx)
	if err != nil {
		log.Printf("⚠️ Pipeline error при создании заказа через gRPC %s: %v", fullID, err)
	}

	// НЕ добавляем заказ в активные сразу - он появится только когда наступит VisibleAt
	// Сохраняем заказ в отдельный список ожидающих заказов
	if !visibleAt.IsZero() {
		// Сохраняем время начала слота и время показа для проверки
		s.redisUtil.Set(fmt.Sprintf("order:slot:start:%s", fullID), slotStartTime.Format(time.RFC3339), 24*time.Hour)
		s.redisUtil.Set(fmt.Sprintf("order:visible_at:%s", fullID), visibleAt.Format(time.RFC3339), 24*time.Hour)

		// Добавляем в список ожидающих заказов (не в активные!)
		s.redisUtil.SAdd("erp:orders:pending_slots", fullID)

		log.Printf("📅 Заказ %s назначен на слот %s (время начала: %s UTC, будет показан: %s UTC)",
			fullID, slotID, slotStartTime.Format("15:04:05"), visibleAt.Format("15:04:05"))
	}

	// 4. Сохраняем заказ в PostgreSQL (асинхронно, не блокируем ответ!)
	if s.orderService != nil {
		go func() {
			// Конвертируем pbOrder в models.PizzaOrder для сохранения в БД
			order := models.PizzaOrder{
				ID:                pbOrder.Id,
				DisplayID:         pbOrder.DisplayId,
				CustomerID:        int(pbOrder.CustomerId),
				CustomerFirstName: pbOrder.CustomerFirstName,
				CustomerLastName:  pbOrder.CustomerLastName,
				CustomerPhone:     pbOrder.CustomerPhone,
				DeliveryAddress:   pbOrder.DeliveryAddress,
				PaymentMethod:     "", // Можно добавить в protobuf
				IsPickup:          pbOrder.IsPickup,
				PickupLocationID:  pbOrder.PickupLocationId,
				BranchID:          pbOrder.BranchId,
				TotalPrice:        int(pbOrder.TotalPrice),
				Status:            pbOrder.Status,
				CreatedAt:         now,
				TargetSlotID:      pbOrder.TargetSlotId,
				VisibleAt:         visibleAt,
			}

			// Конвертируем pbItems в PizzaItem
			for _, pbItem := range pbOrder.Items {
				item := models.PizzaItem{
					PizzaName:          pbItem.PizzaName,
					Quantity:           int(pbItem.Quantity),
					Price:              int(pbItem.Price),
					Ingredients:        pbItem.Ingredients,
					Extras:             pbItem.Extras,
					ExcludeIngredients: pbItem.ExcludeIngredients,
				}
				// Конвертируем ingredient_amounts
				if pbItem.IngredientAmounts != nil {
					item.IngredientAmounts = make(map[string]int)
					for k, v := range pbItem.IngredientAmounts {
						item.IngredientAmounts[k] = int(v)
					}
				}
				order.Items = append(order.Items, item)
			}

			if err := s.orderService.SaveOrder(order); err != nil {
				log.Printf("⚠️ Ошибка сохранения заказа %s в PostgreSQL: %v", fullID, err)
			} else {
				log.Printf("✅ Заказ %s сохранен в PostgreSQL", fullID)
			}
		}()
	}

	// 5. Отправляем бинарный Protobuf в Kafka (асинхронно, не блокируем ответ!)
	if s.kafkaWriter != nil {
		go func() {
			// Используем background context с таймаутом для асинхронной отправки
			// (не ctx из запроса, он может быть отменен!)
			bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			// Отправляем бинарные Protobuf данные в Kafka
			err := s.kafkaWriter.WriteMessages(bgCtx, kafka.Message{
				Key:   []byte(fullID), // Ключ = ID заказа
				Value: orderBytes,     // Бинарный Protobuf (БЕЗ JSON!)
			})
			if err != nil {
				errStr := err.Error()
				if strings.Contains(errStr, "Unknown Topic Or Partition") {
					log.Printf("⚠️ Kafka (pizza-orders): заказ %s — топик не найден. Проверь: 1) топик создан (kafka-init или auto-create); 2) KAFKA_BROKERS доступен с этой машины (из хоста — localhost:9092, из Docker — zephyrvpn_kafka:29092). Ошибка: %s", fullID, errStr)
				} else if !strings.Contains(errStr, "context canceled") {
					log.Printf("⚠️ Kafka error при отправке заказа %s: %v", fullID, err)
				}
			} else {
				atomic.AddInt64(&s.kafkaSentCount, 1)
				log.Printf("✅ gRPC: заказ %s записан в топик pizza-orders (%d байт)", fullID, len(orderBytes))
			}
		}()
	}

	// 5. Отвечаем мгновенно (не ждем Kafka!)
	return &pb.OrderResponse{
		OrderId:   fullID,
		DisplayId: displayID,
		Status:    "accepted_via_grpc",
	}, nil
}

// CreateOrderFull создаёт один заказ с несколькими позициями (Back-Office). Логика как у HTTP CreateOrder: цены из меню, слот, Redis, Kafka, PostgreSQL.
func (s *OrderGRPCServer) CreateOrderFull(ctx context.Context, req *pb.CreateOrderFullRequest) (*pb.OrderResponse, error) {
	if req == nil || len(req.GetItems()) == 0 {
		return nil, fmt.Errorf("заказ должен содержать хотя бы одну позицию")
	}

	fullID := uuid.New().String()
	re := regexp.MustCompile(`\d+`)
	digits := re.FindAllString(fullID, -1)
	digitsOnly := strings.Join(digits, "")
	if len(digitsOnly) < 4 {
		digitsOnly = "0000"
	}
	displayID := digitsOnly[len(digitsOnly)-4:]
	now := time.Now()

	var pbItems []*pb.PizzaItem
	itemsPrice := int64(0)

	for _, inp := range req.GetItems() {
		pizzaName := inp.GetPizzaName()
		if pizzaName == "" {
			continue
		}
		pizza, _ := models.GetPizza(pizzaName)
		pizzaPricePerUnit := int64(pizza.Price)
		if pizzaPricePerUnit == 0 {
			pizzaPricePerUnit = 500
		}
		extrasPricePerUnit := int64(0)
		for _, extraName := range inp.GetExtras() {
			if extra, exists := models.GetExtra(extraName); exists {
				extrasPricePerUnit += int64(extra.Price)
			}
		}
		pricePerUnit := pizzaPricePerUnit + extrasPricePerUnit
		quantity := inp.GetQuantity()
		if quantity <= 0 {
			quantity = 1
		}
		itemsPrice += pricePerUnit * int64(quantity)

		ingredients := inp.GetIngredients()
		if len(ingredients) == 0 && pizza.Ingredients != nil {
			ingredients = pizza.Ingredients
		}
		var ingredientAmounts map[string]int32
		if pizza.IngredientAmounts != nil {
			ingredientAmounts = make(map[string]int32)
			for k, v := range pizza.IngredientAmounts {
				ingredientAmounts[k] = int32(v)
			}
		} else if len(ingredients) > 0 {
			gen := generateIngredientAmounts(ingredients)
			ingredientAmounts = make(map[string]int32)
			for k, v := range gen {
				ingredientAmounts[k] = int32(v)
			}
		}
		pricePerUnit32 := int32(pricePerUnit)
		if pricePerUnit > int64(^uint32(0)>>1) {
			pricePerUnit32 = int32(^uint32(0) >> 1)
		}
		h1Extras := inp.GetComboHalf1Extras()
		h1Excl := inp.GetComboHalf1ExcludeIngredients()
		h2Extras := inp.GetComboHalf2Extras()
		h2Excl := inp.GetComboHalf2ExcludeIngredients()
		// Лог комбо-половинок: видно, пришли ли с клиента (Back-Office) или пусто
		if len(h1Extras) > 0 || len(h1Excl) > 0 || len(h2Extras) > 0 || len(h2Excl) > 0 {
			log.Printf("🍕 CreateOrderFull комбо-позиция: %q half1_extras=%v half1_exclude=%v half2_extras=%v half2_exclude=%v",
				pizzaName, h1Extras, h1Excl, h2Extras, h2Excl)
		}
		pbItems = append(pbItems, &pb.PizzaItem{
			PizzaName:                    pizzaName,
			Quantity:                     quantity,
			Price:                        pricePerUnit32,
			Ingredients:                  ingredients,
			IngredientAmounts:            ingredientAmounts,
			Extras:                       inp.GetExtras(),
			ExcludeIngredients:           inp.GetExcludeIngredients(),
			IsSetItem:                    false,
			ComboHalf1Extras:             h1Extras,
			ComboHalf1ExcludeIngredients: h1Excl,
			ComboHalf2Extras:             h2Extras,
			ComboHalf2ExcludeIngredients: h2Excl,
		})
	}

	if len(pbItems) == 0 {
		return nil, fmt.Errorf("нет валидных позиций в заказе")
	}

	// branch_id для KDS и проверки остатков; fallback: самовывоз → pickup_location_id
	branchID := req.GetBranchId()
	if branchID == "" && req.GetPickupLocationId() != "" {
		branchID = req.GetPickupLocationId()
	}

	// Проверка остатков и уведомление в KDS при нехватке (как в HTTP)
	if branchID != "" && s.stockService != nil && s.notificationProducer != nil && s.gormDB != nil {
		itemsForCheck := make([]models.PizzaItem, 0, len(pbItems))
		for _, it := range pbItems {
			ingredients := it.GetIngredients()
			extras := it.GetExtras()
			ingredientAmounts := make(map[string]int)
			if it.IngredientAmounts != nil {
				for k, v := range it.IngredientAmounts {
					ingredientAmounts[k] = int(v)
				}
			}
			itemsForCheck = append(itemsForCheck, models.PizzaItem{
				PizzaName:         it.GetPizzaName(),
				Quantity:          int(it.GetQuantity()),
				Ingredients:       ingredients,
				Extras:            extras,
				IngredientAmounts: ingredientAmounts,
			})
		}
		CheckInventoryAndNotify(itemsForCheck, branchID, s.stockService, s.gormDB, s.notificationProducer)
	}

	itemsPrice32 := int32(itemsPrice)
	if itemsPrice > int64(^uint32(0)>>1) {
		itemsPrice32 = int32(^uint32(0) >> 1)
	}
	deliveryFee := req.GetDeliveryFee()
	if req.GetIsPickup() {
		deliveryFee = 0
	}
	discountAmount := req.GetDiscountAmount()
	if req.GetDiscountPercent() > 0 && discountAmount == 0 {
		discountAmount = (itemsPrice32 * req.GetDiscountPercent()) / 100
	}
	finalPrice := itemsPrice32 + deliveryFee - discountAmount
	if finalPrice < 0 {
		finalPrice = 0
	}

	itemsCount := 0
	for _, item := range pbItems {
		itemsCount += int(item.Quantity)
	}
	slotID, slotStartTime, visibleAt, err := s.slotService.AssignSlot(fullID, int(finalPrice), itemsCount)
	if err != nil {
		log.Printf("❌ CreateOrderFull: не удалось назначить слот для заказа %s: %v", fullID, err)
		return nil, fmt.Errorf("не удалось назначить временной слот: %w", err)
	}

	if branchID == "" {
		log.Printf("⚠️ CreateOrderFull: заказ %s без branch_id и без pickup_location_id — на KDS по филиалу не попадёт", fullID)
	} else if req.GetBranchId() == "" && req.GetPickupLocationId() != "" {
		log.Printf("⚠️ CreateOrderFull: branch_id не передан, используем pickup_location_id=%s для заказа %s (KDS увидит заказ)", branchID, fullID)
	}

	pbOrder := &pb.PizzaOrder{
		Id:                fullID,
		DisplayId:         displayID,
		CustomerId:        req.GetCustomerId(),
		CreatedAt:         now.UnixNano(),
		Status:            "pending",
		TotalPrice:        itemsPrice32,
		DiscountAmount:    discountAmount,
		DiscountPercent:   req.GetDiscountPercent(),
		FinalPrice:        finalPrice,
		Items:             pbItems,
		IsSet:             false,
		SetName:           "",
		TargetSlotId:      slotID,
		VisibleAt:         visibleAt.Format(time.RFC3339),
		CustomerFirstName: req.GetCustomerFirstName(),
		CustomerLastName:  req.GetCustomerLastName(),
		CustomerPhone:     req.GetCustomerPhone(),
		DeliveryAddress:   req.GetDeliveryAddress(),
		IsPickup:          req.GetIsPickup(),
		PickupLocationId:  req.GetPickupLocationId(),
		BranchId:          branchID,
	}

	orderBytes, err := proto.Marshal(pbOrder)
	if err != nil {
		log.Printf("⚠️ CreateOrderFull: Protobuf Marshal error: %v", err)
		return nil, err
	}

	pipe := s.redisUtil.Pipeline()
	redisCtx := s.redisUtil.Context()
	pipe.Set(redisCtx, fmt.Sprintf("erp:order:%s", fullID), orderBytes, 24*time.Hour)
	if !slotStartTime.IsZero() {
		pipe.Set(redisCtx, fmt.Sprintf("order:slot:start:%s", fullID), slotStartTime.Format(time.RFC3339), 24*time.Hour)
	}
	pipe.LPush(redisCtx, "kitchen:orders:queue", fullID)
	pipe.Incr(redisCtx, "orders:total")
	pipe.Incr(redisCtx, "erp:orders:pending")
	if branchID != "" {
		pipe.Set(redisCtx, fmt.Sprintf("order:branch_id:%s", fullID), branchID, 24*time.Hour)
	}
	if _, err = pipe.Exec(redisCtx); err != nil {
		log.Printf("⚠️ CreateOrderFull: Redis pipeline error %s: %v", fullID, err)
	}
	if !visibleAt.IsZero() {
		s.redisUtil.Set(fmt.Sprintf("order:slot:start:%s", fullID), slotStartTime.Format(time.RFC3339), 24*time.Hour)
		s.redisUtil.Set(fmt.Sprintf("order:visible_at:%s", fullID), visibleAt.Format(time.RFC3339), 24*time.Hour)
		s.redisUtil.SAdd("erp:orders:pending_slots", fullID)
		log.Printf("📅 CreateOrderFull: заказ %s в слот %s (показан: %s UTC)", fullID, slotID, visibleAt.Format("15:04:05"))
	}

	if s.orderService != nil {
		go func() {
			order := models.PizzaOrder{
				ID:                pbOrder.Id,
				DisplayID:         pbOrder.DisplayId,
				CustomerID:        int(pbOrder.CustomerId),
				CustomerFirstName: pbOrder.CustomerFirstName,
				CustomerLastName:  pbOrder.CustomerLastName,
				CustomerPhone:     pbOrder.CustomerPhone,
				DeliveryAddress:   pbOrder.DeliveryAddress,
				IsPickup:          pbOrder.IsPickup,
				PickupLocationID:  pbOrder.PickupLocationId,
				BranchID:          pbOrder.BranchId,
				TotalPrice:        int(pbOrder.TotalPrice),
				Status:            pbOrder.Status,
				CreatedAt:         now,
				TargetSlotID:      pbOrder.TargetSlotId,
				VisibleAt:         visibleAt,
			}
			for _, pbItem := range pbOrder.Items {
				item := models.PizzaItem{
					PizzaName:                    pbItem.PizzaName,
					Quantity:                     int(pbItem.Quantity),
					Price:                        int(pbItem.Price),
					Ingredients:                  pbItem.Ingredients,
					Extras:                       pbItem.Extras,
					ExcludeIngredients:           pbItem.ExcludeIngredients,
					ComboHalf1Extras:             pbItem.GetComboHalf1Extras(),
					ComboHalf1ExcludeIngredients: pbItem.GetComboHalf1ExcludeIngredients(),
					ComboHalf2Extras:             pbItem.GetComboHalf2Extras(),
					ComboHalf2ExcludeIngredients: pbItem.GetComboHalf2ExcludeIngredients(),
				}
				if pbItem.IngredientAmounts != nil {
					item.IngredientAmounts = make(map[string]int)
					for k, v := range pbItem.IngredientAmounts {
						item.IngredientAmounts[k] = int(v)
					}
				}
				order.Items = append(order.Items, item)
			}
			if err := s.orderService.SaveOrder(order); err != nil {
				log.Printf("⚠️ CreateOrderFull: ошибка сохранения заказа %s в PostgreSQL: %v", fullID, err)
			} else {
				log.Printf("✅ CreateOrderFull: заказ %s сохранён в PostgreSQL", fullID)
			}
			// HIGHLOAD: создаём маппинг станций ДО того, как заказ станет видимым на KDS
			if s.stationAssignService != nil {
				if err := s.stationAssignService.AssignOrderToStations(&order); err != nil {
					log.Printf("⚠️ CreateOrderFull: ошибка распределения по станциям (заказ %s будет в degraded mode): %v", fullID, err)
				}
			}
		}()
	}

	if s.kafkaWriter != nil {
		go func() {
			bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := s.kafkaWriter.WriteMessages(bgCtx, kafka.Message{Key: []byte(fullID), Value: orderBytes})
			if err != nil {
				errStr := err.Error()
				if strings.Contains(errStr, "Unknown Topic Or Partition") {
					log.Printf("⚠️ CreateOrderFull Kafka (pizza-orders): заказ %s — топик не найден. KAFKA_BROKERS с этой машины должен быть доступен (хост: localhost:9092, Docker: zephyrvpn_kafka:9092). Ошибка: %s", fullID, errStr)
				} else if !strings.Contains(errStr, "context canceled") {
					log.Printf("⚠️ CreateOrderFull: Kafka error для заказа %s: %v", fullID, err)
				}
			} else {
				atomic.AddInt64(&s.kafkaSentCount, 1)
				log.Printf("✅ CreateOrderFull: заказ %s записан в топик pizza-orders (%d байт)", fullID, len(orderBytes))
			}
		}()
	}

	return &pb.OrderResponse{
		OrderId:   fullID,
		DisplayId: displayID,
		Status:    "accepted_via_grpc_full",
	}, nil
}
