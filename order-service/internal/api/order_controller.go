package api

import (
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"zephyrvpn/order-service/internal/clients"
	"zephyrvpn/order-service/internal/models"
	"zephyrvpn/order-service/internal/services"
)

type OrderController struct {
	orderService services.OrderService
	menuClient   *clients.MenuClient // gRPC клиент для получения меню
}

func NewOrderController(orderService services.OrderService, menuClient *clients.MenuClient) *OrderController {
	return &OrderController{
		orderService: orderService,
		menuClient:   menuClient,
	}
}

// CreateOrderRequest тело запроса для HTTP-создания заказа (только для внешних интеграций).
// Основное создание заказов — через gRPC (OrderGRPCServer.CreateOrder → Kafka pizza-orders).
type CreateOrderRequest struct {
	CustomerID        int                `json:"customer_id,omitempty"`
	CustomerFirstName string             `json:"customer_first_name,omitempty"`
	CustomerLastName  string             `json:"customer_last_name,omitempty"`
	CustomerPhone     string             `json:"customer_phone,omitempty"`
	DeliveryAddress   string             `json:"delivery_address,omitempty"`
	IsPickup          bool               `json:"is_pickup"`
	PickupLocationID  string             `json:"pickup_location_id,omitempty"` // Только для самовывоза
	// BranchID НЕ принимаем при создании - его установит routing-service через UpdateOrderBranch
	Items             []models.PizzaItem `json:"items" binding:"required"`
	IsSet             bool               `json:"is_set"`
	SetName           string             `json:"set_name,omitempty"`
	DeliveryFee       int                `json:"delivery_fee,omitempty"` // Цена доставки в рублях
	DiscountAmount    int                `json:"discount_amount,omitempty"` // Сумма скидки в рублях
	DiscountPercent   int                `json:"discount_percent,omitempty"` // Процент скидки
}

// CreateOrder — HTTP-обработчик только для внешних интеграций (ERP, партнёры).
// Обычные заказы создаются через gRPC; запись в Kafka (pizza-orders) идёт оттуда.
func (oc *OrderController) CreateOrder(c *gin.Context) {
	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid data", "details": err.Error()})
		return
	}

	// Валидация пицц через gRPC (menu-service) - получаем ТОЛЬКО минимальные данные
	if oc.menuClient != nil {
		for _, item := range req.Items {
			exists, _, err := oc.menuClient.ValidatePizza(c.Request.Context(), item.PizzaName)
			if err != nil {
				log.Printf("⚠️ Ошибка валидации пиццы %s через menu-service: %v", item.PizzaName, err)
				c.JSON(http.StatusInternalServerError, gin.H{
					"error": "Failed to validate menu items",
				})
				return
			}
			if !exists {
				c.JSON(http.StatusBadRequest, gin.H{
					"error": fmt.Sprintf("Пицца '%s' не найдена в меню", item.PizzaName),
				})
				return
			}
		}
	} else {
		// Fallback на старую валидацию (если menu-service недоступен)
		log.Println("⚠️ MenuClient не доступен, используем fallback валидацию")
		for _, item := range req.Items {
			if _, exists := models.GetPizza(item.PizzaName); !exists {
				c.JSON(http.StatusBadRequest, gin.H{
					"error": fmt.Sprintf("Пицца '%s' не найдена в меню", item.PizzaName),
				})
				return
			}
		}
	}

	// Проверка остатков: при нехватке не блокируем заказ — отправляем уведомление в Kafka для KDS
	// StockService опционален - пропускаем проверку остатков
	// TODO: Добавить проверку остатков через inventory-service когда он будет готов
	/*
	if oc.stockService != nil && req.BranchID != "" {
		var gormDB *gorm.DB
		if oc.stockService != nil {
			gormDB = oc.stockService.GetDB()
		}
		CheckInventoryAndNotify(req.Items, req.BranchID, oc.stockService, gormDB, oc.notificationProducer)
	}
	*/

	// Вычисляем общую стоимость товаров (без доставки и скидок)
	itemsPrice := 0
	items := make([]models.PizzaItem, len(req.Items))
	for i, item := range req.Items {
		pizza, _ := models.GetPizza(item.PizzaName)
		// Цена пиццы без допов
		pizzaPrice := pizza.Price
		
		// Цена допов за единицу
		extrasPrice := 0
		if len(item.Extras) > 0 {
			log.Printf("   🔍 Обработка допов для '%s': %v", item.PizzaName, item.Extras)
			allExtras := models.GetAllExtras()
			log.Printf("   📋 Доступные допы в меню (%d шт): %v", len(allExtras), func() []string {
				names := make([]string, 0, len(allExtras))
				for name := range allExtras {
					names = append(names, name)
				}
				return names
			}())
		}
		for _, extraName := range item.Extras {
			extra, exists := models.GetExtra(extraName)
			if exists {
				extrasPrice += extra.Price
				log.Printf("   ✅ Доп '%s' найден, цена: %d руб", extraName, extra.Price)
			} else {
				log.Printf("   ❌ Доп '%s' НЕ найден в меню!", extraName)
			}
		}
		if extrasPrice > 0 {
			log.Printf("   💰 Итого допы: %d руб", extrasPrice)
		}
		
		// Общая цена за единицу (пицца + допы)
		pricePerUnit := pizzaPrice + extrasPrice
		
		// Общая цена за все количество
		itemPrice := pricePerUnit * item.Quantity
		itemsPrice += itemPrice
		
		// Копируем item (включая поля SetName и IsSetItem)
		items[i] = item
		// Устанавливаем цены
		items[i].Price = pricePerUnit       // Общая цена за единицу
		items[i].PizzaPrice = pizzaPrice    // Цена пиццы без допов
		items[i].ExtrasPrice = extrasPrice  // Цена допов
		
		// Берем дозировки ингредиентов из модели пиццы
		if pizza, exists := models.GetPizza(item.PizzaName); exists {
			if pizza.IngredientAmounts != nil {
				items[i].IngredientAmounts = pizza.IngredientAmounts
			} else {
				// Fallback: если дозировки нет в модели, используем стандартные
				items[i].IngredientAmounts = generateIngredientAmounts(item.Ingredients)
			}
		} else {
			// Fallback: если пицца не найдена, используем стандартные дозировки
			items[i].IngredientAmounts = generateIngredientAmounts(item.Ingredients)
		}
	}
	
	// Рассчитываем цену доставки (только если не самовывоз)
	// TODO: В будущем будет расчет на основе суммы заказа и геолокации клиента
	// Пока что доставка бесплатная для теста
	deliveryFee := 0
	if !req.IsPickup && req.DeliveryFee > 0 {
		deliveryFee = req.DeliveryFee
	}
	// Если delivery_fee не передан, доставка бесплатная (0)
	
	// Рассчитываем скидку
	discountAmount := req.DiscountAmount
	if req.DiscountPercent > 0 && discountAmount == 0 {
		// Если передан процент скидки, рассчитываем сумму скидки от суммы товаров
		discountAmount = (itemsPrice * req.DiscountPercent) / 100
	}
	
	// Итоговая цена: товары + доставка - скидка
	totalPrice := itemsPrice + deliveryFee
	finalPrice := totalPrice - discountAmount

	// Генерируем полный ID
	fullID := uuid.New().String()
	// Извлекаем только цифры из UUID и берем последние 4
	re := regexp.MustCompile(`\d+`)
	digits := re.FindAllString(fullID, -1)
	digitsOnly := strings.Join(digits, "")
	if len(digitsOnly) < 4 {
		digitsOnly = "0000" // Fallback если цифр мало
	}
	displayID := digitsOnly[len(digitsOnly)-4:] // Последние 4 цифры

	// 🎯 Capacity-Based Slot Scheduling: назначаем слот ПЕРЕД созданием заказа
	// Считаем общее количество элементов (пицц) в заказе
	itemsCount := 0
	for _, item := range items {
		itemsCount += item.Quantity
	}
	
	// Логируем информацию о товарах и цене для отладки
	log.Printf("🛒 Детали заказа: %d позиций товаров, всего единиц: %d", len(items), itemsCount)
	for i, item := range items {
		log.Printf("   [%d] %s x%d = %d руб (допы: %v)", i+1, item.PizzaName, item.Quantity, 
			item.Price, item.Extras)
	}
	log.Printf("💰 Расчет цены: товары=%d руб, доставка=%d руб, скидка=%d руб, итого=%d руб (финальная=%d руб)", 
		itemsPrice, deliveryFee, discountAmount, totalPrice, finalPrice)
	
	// Создаем заказ (без слотов и станций - это делают другие сервисы)
	order := &models.PizzaOrder{
		ID:                 fullID,
		DisplayID:          displayID,
		CustomerID:         req.CustomerID,
		CustomerFirstName: req.CustomerFirstName,
		CustomerLastName:  req.CustomerLastName,
		CustomerPhone:      req.CustomerPhone,
		DeliveryAddress:    req.DeliveryAddress,
		IsPickup:           req.IsPickup,
		PickupLocationID:   req.PickupLocationID,
		Items:              items,
		IsSet:              req.IsSet,
		SetName:            req.SetName,
		TotalPrice:         itemsPrice,
		DiscountAmount:     discountAmount,
		DiscountPercent:    req.DiscountPercent,
		FinalPrice:         finalPrice,
		CreatedAt:          time.Now(),
		Status:             "pending",
		// BranchID НЕ устанавливаем - его установит routing-service через UpdateOrderBranch
		BranchID:           "", // Пусто - routing-service установит после определения филиала
	}

	// Создаем заказ через OrderService (валидация + сохранение)
	if err := oc.orderService.CreateOrder(c.Request.Context(), order); err != nil {
		log.Printf("❌ CreateOrder: ошибка создания заказа %s: %v", fullID, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to create order",
			"details": err.Error(),
		})
		return
	}

	log.Printf("✅ Заказ создан: ID=%s, товары=%d руб, доставка=%d руб, скидка=%d руб, итого=%d руб", 
		order.ID, order.TotalPrice, deliveryFee, order.DiscountAmount, order.FinalPrice)

	c.JSON(http.StatusOK, gin.H{
		"order_id":     order.ID,
		"display_id":   order.DisplayID,
		"total_price":  order.TotalPrice,  // Цена товаров без доставки (в рублях)
		"final_price":  order.FinalPrice,  // Итоговая цена: товары + доставка - скидка (в рублях)
		"delivery_fee": deliveryFee,       // Цена доставки (в рублях, сейчас 0 - бесплатно)
		"items_count":  itemsCount,        // Количество единиц товара
		"items_price":  itemsPrice,        // Цена всех товаров (для отладки)
		"status":       "accepted",
	})
}

// saveOrder удален - сохранение заказа теперь через OrderService.CreateOrder

// sendToERP удален - логика слотов и станций вынесена в другие сервисы

func GetAvailablePizzas() map[string]models.Pizza {
	return models.GetAllPizzas() // Потокобезопасная копия
}

func GetAvailableExtras() map[string]models.Extra {
	return models.GetAllExtras() // Потокобезопасная копия
}

func GetAvailableSets() map[string]models.PizzaSet {
	return models.GetAllSets() // Потокобезопасная копия
}

// generateIngredientAmounts генерирует дозировки ингредиентов в граммах
// Сыр моцарелла всегда 150г, остальные ингредиенты имеют стандартные дозировки
func generateIngredientAmounts(ingredients []string) map[string]int {
	amounts := make(map[string]int)
	
	// Стандартные дозировки ингредиентов (в граммах)
	standardAmounts := map[string]int{
		"сыр моцарелла":     150, // Всегда 150г
		"бекон":             80,
		"яйцо":              100, // 1 яйцо ~50г, но на пиццу обычно 2
		"помидоры":          120,
		"лук":               60,
		"соус":              80,
		"колбаса":           100,
		"огурцы маринованные": 80,
		"оливки":            50,
		"пепперони":         100,
		"острый перец":      30,
		"базилик":           10,
		"грибы":             100,
		"ветчина":           80,
		"колбаса охотничья": 100,
		"курица":            120,
	}
	
	for _, ing := range ingredients {
		// Приводим к нижнему регистру для сравнения
		ingLower := strings.ToLower(ing)
		if amount, exists := standardAmounts[ingLower]; exists {
			amounts[ing] = amount
		} else {
			// Если ингредиент не найден, используем стандартную дозировку 80г
			amounts[ing] = 80
		}
	}
	
	return amounts
}

