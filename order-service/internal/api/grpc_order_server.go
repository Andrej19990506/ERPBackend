package api

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
	"google.golang.org/protobuf/proto"
	"zephyrvpn/order-service/internal/clients"
	"zephyrvpn/order-service/internal/models"
	"zephyrvpn/order-service/internal/pb"
	"zephyrvpn/order-service/internal/services"
)

// OrderGRPCServer - упрощенная версия для order-service
// Order-service отвечает ТОЛЬКО за создание, хранение и минимальную валидацию заказов
type OrderGRPCServer struct {
	pb.UnimplementedOrderServiceServer
	orderService services.OrderService
	menuClient   *clients.MenuClient // gRPC клиент для получения меню
	kafkaWriter  *kafka.Writer
}

// NewOrderGRPCServer создает новый gRPC сервер для заказов
func NewOrderGRPCServer(kafkaBrokers string, username, password, caCert string, orderService services.OrderService, menuClient *clients.MenuClient) *OrderGRPCServer {
	var kafkaWriter *kafka.Writer
	if kafkaBrokers != "" {
		brokers := ParseKafkaBrokers(kafkaBrokers)
		bootstrapAddr := brokers[0]
		kafkaWriter = &kafka.Writer{
			Addr:                   kafka.TCP(bootstrapAddr),
			Topic:                  "pizza-orders",
			Balancer:               &kafka.LeastBytes{},
			Async:                  true,
			AllowAutoTopicCreation: true,
		}
		log.Printf("✅ Kafka producer (pizza-orders) подключен к %s", bootstrapAddr)
	} else {
		log.Println("⚠️ Kafka producer НЕ создан: KAFKA_BROKERS не установлен")
	}

	return &OrderGRPCServer{
		orderService: orderService,
		menuClient:   menuClient,
		kafkaWriter:  kafkaWriter,
	}
}

// Close закрывает Kafka writer
func (s *OrderGRPCServer) Close() error {
	if s.kafkaWriter != nil {
		return s.kafkaWriter.Close()
	}
	return nil
}

// CreateOrder создает новый заказ (упрощенная версия)
// Вся логика со слотами, станциями, проверкой остатков вынесена в другие сервисы
func (s *OrderGRPCServer) CreateOrder(ctx context.Context, req *pb.PizzaOrderRequest) (*pb.OrderResponse, error) {
	log.Printf("📦 CreateOrder gRPC: получен запрос на создание заказа, пицца: '%s', количество: %d", req.PizzaName, req.Quantity)
	
	// Генерируем ID заказа
	fullID := uuid.New().String()
	re := regexp.MustCompile(`\d+`)
	digits := re.FindAllString(fullID, -1)
	digitsOnly := strings.Join(digits, "")
	if len(digitsOnly) < 4 {
		digitsOnly = "0000"
	}
	displayID := digitsOnly[len(digitsOnly)-4:]
	now := time.Now()

	// Создаем позиции заказа
	var items []models.PizzaItem
	totalPrice := 0

	// Проверяем, не заказал ли юзер СЕТ
	if set, ok := models.GetSet(req.PizzaName); ok {
		for _, item := range set.Items {
			items = append(items, item)
			totalPrice += item.Price * item.Quantity
		}
	} else if req.PizzaName != "" {
		// Одиночная пицца - валидация и получение данных через gRPC (menu-service)
		pizzaPrice := 500 // Базовая цена по умолчанию
		var ingredients []string
		
		if s.menuClient != nil {
			// Получаем ТОЛЬКО минимальные данные из menu-service через gRPC (PizzaInfo)
			log.Printf("🔍 CreateOrder: запрашиваем пиццу '%s' через menu-service", req.PizzaName)
			pizzaInfo, err := s.menuClient.GetPizza(ctx, req.PizzaName)
			if err != nil {
				log.Printf("❌ CreateOrder: ошибка получения пиццы '%s' через menu-service: %v", req.PizzaName, err)
				return nil, fmt.Errorf("не удалось получить данные пиццы '%s': %w", req.PizzaName, err)
			}
			if pizzaInfo == nil {
				log.Printf("❌ CreateOrder: пицца '%s' не найдена в меню menu-service", req.PizzaName)
				return nil, fmt.Errorf("пицца '%s' не найдена в меню", req.PizzaName)
			}
			log.Printf("✅ CreateOrder: пицца '%s' найдена, цена: %d, ингредиентов: %d", req.PizzaName, pizzaInfo.Price, len(pizzaInfo.Ingredients))
			pizzaPrice = int(pizzaInfo.Price)
			ingredients = pizzaInfo.Ingredients
		} else {
			// Fallback на старую логику
			log.Printf("⚠️ CreateOrder: menuClient == nil, используем fallback на models.GetPizza для '%s'", req.PizzaName)
			if pizza, exists := models.GetPizza(req.PizzaName); exists {
				log.Printf("✅ CreateOrder: пицца '%s' найдена в models, цена: %d", req.PizzaName, pizza.Price)
				pizzaPrice = pizza.Price
				ingredients = pizza.Ingredients
			} else {
				log.Printf("❌ CreateOrder: пицца '%s' не найдена в models", req.PizzaName)
				return nil, fmt.Errorf("пицца '%s' не найдена в меню", req.PizzaName)
			}
		}

		extrasPrice := 0
		for _, extraName := range req.Extras {
			if s.menuClient != nil {
				// Валидация допа через gRPC (получаем ТОЛЬКО ExtraInfo)
				exists, extraInfo, err := s.menuClient.ValidateExtra(ctx, extraName)
				if err != nil {
					log.Printf("⚠️ CreateOrder: ошибка валидации допа %s: %v", extraName, err)
				} else if exists && extraInfo != nil {
					extrasPrice += int(extraInfo.Price)
				}
			} else {
				// Fallback
				if extra, exists := models.GetExtra(extraName); exists {
					extrasPrice += extra.Price
				}
			}
		}

		quantity := int(req.Quantity)
		if quantity <= 0 {
			quantity = 1
		}

		if len(ingredients) == 0 {
			// Если ингредиенты не получены, используем из запроса
			ingredients = req.Ingredients
		}

		item := models.PizzaItem{
			PizzaName:   req.PizzaName,
			Quantity:    quantity,
			Price:       pizzaPrice + extrasPrice,
			Ingredients: ingredients,
			Extras:      req.Extras,
		}
		items = append(items, item)
		totalPrice = (pizzaPrice + extrasPrice) * quantity
	}

	// Создаем заказ
	// ВАЖНО: branch_id НЕ устанавливаем при создании - его установит routing-service через Kafka
	order := &models.PizzaOrder{
		ID:               fullID,
		DisplayID:        displayID,
		CustomerID:       int(req.CustomerId),
		Items:            items,
		TotalPrice:       totalPrice,
		FinalPrice:       totalPrice, // Без скидок и доставки пока
		CreatedAt:        now,
		Status:           "pending",
		CustomerFirstName: req.CustomerFirstName,
		CustomerLastName:  req.CustomerLastName,
		CustomerPhone:     req.CustomerPhone,
		DeliveryAddress:   req.DeliveryAddress,
		IsPickup:          req.IsPickup,
		// pickup_location_id только для самовывоза (когда клиент сам выбирает филиал)
		PickupLocationID:  req.PickupLocationId,
		// branch_id НЕ устанавливаем - его установит routing-service после определения филиала
		BranchID:          "", // Пусто - routing-service установит через UpdateOrderBranch
	}

	// Создаем заказ через OrderService (валидация + сохранение)
	if err := s.orderService.CreateOrder(ctx, order); err != nil {
		log.Printf("❌ CreateOrder: ошибка создания заказа %s: %v", fullID, err)
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	// Отправляем в Kafka (асинхронно)
	if s.kafkaWriter != nil {
		go func() {
			// Конвертируем в Protobuf для Kafka
			pbOrder := &pb.PizzaOrder{
				Id:                order.ID,
				DisplayId:         order.DisplayID,
				CustomerId:        int32(order.CustomerID),
				TotalPrice:        int32(order.TotalPrice),
				FinalPrice:        int32(order.FinalPrice),
				CreatedAt:         order.CreatedAt.UnixNano(),
				Status:            order.Status,
				CustomerFirstName: order.CustomerFirstName,
				CustomerLastName:  order.CustomerLastName,
				CustomerPhone:     order.CustomerPhone,
				DeliveryAddress:   order.DeliveryAddress,
				IsPickup:          order.IsPickup,
				PickupLocationId:  order.PickupLocationID,
				BranchId:          order.BranchID,
			}

			// Конвертируем Items
			for _, item := range order.Items {
				pbItem := &pb.PizzaItem{
					PizzaName:   item.PizzaName,
					Quantity:    int32(item.Quantity),
					Price:       int32(item.Price),
					Ingredients: item.Ingredients,
					Extras:      item.Extras,
				}
				if item.IngredientAmounts != nil {
					pbItem.IngredientAmounts = make(map[string]int32)
					for k, v := range item.IngredientAmounts {
						pbItem.IngredientAmounts[k] = int32(v)
					}
				}
				pbOrder.Items = append(pbOrder.Items, pbItem)
			}

			orderBytes, err := proto.Marshal(pbOrder)
			if err != nil {
				log.Printf("⚠️ CreateOrder: Protobuf Marshal error: %v", err)
				return
			}

			if err := s.kafkaWriter.WriteMessages(context.Background(), kafka.Message{
				Key:   []byte(fullID),
				Value: orderBytes,
			}); err != nil {
				log.Printf("⚠️ CreateOrder: Kafka error для заказа %s: %v", fullID, err)
			} else {
				log.Printf("✅ CreateOrder: заказ %s записан в Kafka", fullID)
			}
		}()
	}

	return &pb.OrderResponse{
		OrderId:  fullID,
		DisplayId: displayID,
		Status:   "pending",
	}, nil
}

// CreateOrderFull создает полный заказ с несколькими позициями (упрощенная версия)
func (s *OrderGRPCServer) CreateOrderFull(ctx context.Context, req *pb.CreateOrderFullRequest) (*pb.OrderResponse, error) {
	// Аналогично CreateOrder, но с несколькими позициями
	// TODO: Реализовать упрощенную версию
	return nil, fmt.Errorf("CreateOrderFull not implemented yet")
}

