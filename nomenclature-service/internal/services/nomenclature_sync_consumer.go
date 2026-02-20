package services

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
	"gorm.io/gorm"
	"zephyrvpn/nomenclature-service/internal/models"
)

const NomenclatureSyncTopic = "nomenclature-sync-events"
const ConsumerGroupID = "nomenclature-service-sync"

// NomenclatureSyncEvent представляет событие синхронизации номенклатуры (из procurement-service)
type NomenclatureSyncEvent struct {
	EventType          string  `json:"event_type"`           // "create" или "update"
	CatalogItemID      string  `json:"catalog_item_id"`      // ID товара в каталоге поставщиков
	ItemName           string  `json:"item_name"`            // Название товара
	CategoryID         *string `json:"category_id"`          // ID категории
	BaseUnit           string  `json:"base_unit"`            // Базовая единица
	InboundUnit        string  `json:"inbound_unit"`         // Единица закупки
	InboundUnitDisplay string  `json:"inbound_unit_display"` // Отображаемая единица
	ProductionUnit     string  `json:"production_unit"`      // Единица производства
	ConversionFactor   float64 `json:"conversion_factor"`   // Коэффициент конвертации
	CostPrice          float64 `json:"cost_price"`           // Себестоимость
	IsActive           bool    `json:"is_active"`           // Активен ли
	Timestamp          string  `json:"timestamp"`           // Время события
}

// NomenclatureSyncConsumer обрабатывает события синхронизации из Kafka
type NomenclatureSyncConsumer struct {
	reader    *kafka.Reader
	crudService *NomenclatureCRUDService
	db        *gorm.DB
}

// NewNomenclatureSyncConsumer создает новый consumer для синхронизации номенклатуры
func NewNomenclatureSyncConsumer(kafkaBrokers string, crudService *NomenclatureCRUDService, db *gorm.DB) *NomenclatureSyncConsumer {
	if kafkaBrokers == "" {
		log.Println("⚠️ Kafka brokers не указаны, consumer для синхронизации отключен")
		return &NomenclatureSyncConsumer{reader: nil, crudService: crudService, db: db}
	}

	brokers := strings.Split(kafkaBrokers, ",")
	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          NomenclatureSyncTopic,
		GroupID:        ConsumerGroupID,
		MinBytes:       10e3, // 10KB
		MaxBytes:       10e6, // 10MB
		MaxWait:        1 * time.Second,
		CommitInterval: time.Second,
		StartOffset:    kafka.LastOffset, // Читаем только новые сообщения
	})

	log.Printf("✅ Kafka consumer для синхронизации номенклатуры инициализирован (topic: %s, group: %s)", NomenclatureSyncTopic, ConsumerGroupID)
	return &NomenclatureSyncConsumer{
		reader:      reader,
		crudService: crudService,
		db:          db,
	}
}

// Start запускает consumer в отдельной горутине
func (c *NomenclatureSyncConsumer) Start(ctx context.Context) {
	if c.reader == nil {
		log.Println("⚠️ Kafka reader не инициализирован, consumer не запущен")
		return
	}

	go func() {
		log.Println("🔄 Kafka consumer для синхронизации номенклатуры запущен")
		for {
			select {
			case <-ctx.Done():
				log.Println("🛑 Остановка Kafka consumer для синхронизации номенклатуры")
				return
			default:
				// Читаем сообщение с таймаутом
				msg, err := c.reader.FetchMessage(ctx)
				if err != nil {
					if err == context.Canceled {
						return
					}
					log.Printf("⚠️ Ошибка чтения сообщения из Kafka: %v", err)
					time.Sleep(5 * time.Second) // Ждем перед повтором
					continue
				}

				// Обрабатываем сообщение
				if err := c.processMessage(ctx, msg); err != nil {
					log.Printf("⚠️ Ошибка обработки сообщения из Kafka: %v", err)
					// НЕ коммитим сообщение при ошибке - оно будет обработано повторно
					continue
				}

				// Коммитим сообщение после успешной обработки
				if err := c.reader.CommitMessages(ctx, msg); err != nil {
					log.Printf("⚠️ Ошибка коммита сообщения в Kafka: %v", err)
				}
			}
		}
	}()
}

// processMessage обрабатывает одно сообщение из Kafka
func (c *NomenclatureSyncConsumer) processMessage(ctx context.Context, msg kafka.Message) error {
	var event NomenclatureSyncEvent
	if err := json.Unmarshal(msg.Value, &event); err != nil {
		return err
	}

	log.Printf("📨 Получено событие синхронизации: %s для товара '%s' (catalog_item_id: %s)", 
		event.EventType, event.ItemName, event.CatalogItemID)

	switch event.EventType {
	case "create":
		return c.handleCreateEvent(ctx, &event)
	case "update":
		return c.handleUpdateEvent(ctx, &event)
	default:
		log.Printf("⚠️ Неизвестный тип события: %s", event.EventType)
		return nil // Не падаем на неизвестных событиях
	}
}

// handleCreateEvent обрабатывает событие создания товара
func (c *NomenclatureSyncConsumer) handleCreateEvent(ctx context.Context, event *NomenclatureSyncEvent) error {
	// Создаем ингредиент через CRUD сервис
	item := &models.NomenclatureItem{
		Name:               event.ItemName,
		IsSaleable:         false, // Ингредиенты не продаются
		ItemType:           "RAW",
		BaseUnit:           event.BaseUnit,
		InboundUnit:        event.InboundUnit,
		InboundUnitDisplay: event.InboundUnitDisplay,
		ProductionUnit:     event.ProductionUnit,
		ConversionFactor:   event.ConversionFactor,
		CostPrice:          event.CostPrice,
		IsActive:           event.IsActive,
	}

	if event.CategoryID != nil && *event.CategoryID != "" {
		item.CategoryID = event.CategoryID
	}

	if err := c.crudService.CreateItem(item); err != nil {
		log.Printf("❌ Ошибка создания ингредиента '%s' из Kafka события: %v", event.ItemName, err)
		return err
	}

	log.Printf("✅ Ингредиент '%s' создан из Kafka события (ID: %s)", event.ItemName, item.ID)
	
	// TODO: Обновить supplier_catalog_items в procurement-service с nomenclature_id
	// Можно отправить событие обратно в procurement-service или использовать gRPC
	
	return nil
}

// handleUpdateEvent обрабатывает событие обновления товара
func (c *NomenclatureSyncConsumer) handleUpdateEvent(ctx context.Context, event *NomenclatureSyncEvent) error {
	// Ищем товар по catalog_item_id (нужно найти nomenclature_id через supplier_catalog_items)
	// Пока что ищем по имени (не идеально, но работает)
	var existingItem models.NomenclatureItem
	if err := c.db.Where("name = ? AND is_saleable = ?", event.ItemName, false).First(&existingItem).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// Если товар не найден, создаем его (как create)
			log.Printf("ℹ️ Товар '%s' не найден при обновлении, создаем новый", event.ItemName)
			return c.handleCreateEvent(ctx, event)
		}
		return err
	}

	// Обновляем только разрешенные поля
	if event.ItemName != "" {
		existingItem.Name = event.ItemName
	}
	if event.CostPrice > 0 {
		existingItem.CostPrice = event.CostPrice
	}
	if event.CategoryID != nil && *event.CategoryID != "" {
		existingItem.CategoryID = event.CategoryID
	}
	if event.IsActive {
		existingItem.IsActive = event.IsActive
	}
	if event.BaseUnit != "" {
		existingItem.BaseUnit = event.BaseUnit
	}
	if event.InboundUnit != "" {
		existingItem.InboundUnit = event.InboundUnit
	}
	if event.InboundUnitDisplay != "" {
		existingItem.InboundUnitDisplay = event.InboundUnitDisplay
	}
	if event.ProductionUnit != "" {
		existingItem.ProductionUnit = event.ProductionUnit
	}
	if event.ConversionFactor > 0 {
		existingItem.ConversionFactor = event.ConversionFactor
	}

	if err := c.crudService.UpdateItem(existingItem.ID, &existingItem); err != nil {
		log.Printf("❌ Ошибка обновления ингредиента '%s' из Kafka события: %v", event.ItemName, err)
		return err
	}

	log.Printf("✅ Ингредиент '%s' обновлен из Kafka события (ID: %s)", event.ItemName, existingItem.ID)
	
	return nil
}

// Close закрывает Kafka reader
func (c *NomenclatureSyncConsumer) Close() error {
	if c.reader != nil {
		return c.reader.Close()
	}
	return nil
}

