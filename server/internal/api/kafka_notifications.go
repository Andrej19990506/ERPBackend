package api

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/segmentio/kafka-go"
	"gorm.io/gorm"
	"zephyrvpn/server/internal/models"
)

const kitchenNotificationsTopic = "kitchen-notifications"

// KitchenNotificationMessage сообщение для топика Kafka (JSON).
// CategoryCode: warehouse, technologist, hr, production_management.
type KitchenNotificationMessage struct {
	BranchID     string                 `json:"branch_id"`
	StationID    *string                `json:"station_id,omitempty"`
	CategoryCode string                 `json:"category_code"` // warehouse, technologist, hr, production_management
	Type         string                 `json:"type"`
	Title        string                 `json:"title"`
	Message      string                 `json:"message"`
	Payload      map[string]interface{} `json:"payload,omitempty"`
}

// KitchenNotificationProducer пишет уведомления в Kafka
type KitchenNotificationProducer struct {
	writer *kafka.Writer
}

// NewKitchenNotificationProducer создаёт producer для топика kitchen-notifications.
// Все соединения идут на bootstrap-адрес: в Docker брокер отдаёт leader=localhost:9092,
// и контейнер api тогда стучится в себя, а не в Kafka — получается Unknown Topic Or Partition.
func NewKitchenNotificationProducer(brokers string, username, password, caCert string) *KitchenNotificationProducer {
	brokerList := ParseKafkaBrokers(brokers)
	if len(brokerList) == 0 {
		return nil
	}
	bootstrapAddr := brokerList[0]
	writer := &kafka.Writer{
		Addr:                   kafka.TCP(bootstrapAddr),
		Topic:                  kitchenNotificationsTopic,
		Balancer:               &kafka.LeastBytes{},
		AllowAutoTopicCreation: true, // не кэшировать «битые» метаданные; продюсер подхватит топик после старта Kafka
	}
	log.Printf("✅ KitchenNotificationProducer: брокер %s, топик %s", bootstrapAddr, kitchenNotificationsTopic)
	return &KitchenNotificationProducer{writer: writer}
}

// Publish отправляет уведомление в Kafka (не блокирует заказ; KDS получит через consumer + WS)
func (p *KitchenNotificationProducer) Publish(msg KitchenNotificationMessage) {
	if p == nil || p.writer == nil {
		return
	}
	payload := msg.Payload
	if payload == nil {
		payload = make(map[string]interface{})
	}
	body, err := json.Marshal(msg)
	if err != nil {
		log.Printf("⚠️ KitchenNotificationProducer: marshal error: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := p.writer.WriteMessages(ctx, kafka.Message{Value: body}); err != nil {
		log.Printf("⚠️ KitchenNotificationProducer: write error: %v", err)
		return
	}
	log.Printf("📤 Kitchen notification sent to Kafka: type=%s title=%s", msg.Type, msg.Title)
}

// Close закрывает writer
func (p *KitchenNotificationProducer) Close() error {
	if p == nil || p.writer == nil {
		return nil
	}
	return p.writer.Close()
}

// KafkaNotificationsConsumer читает топик kitchen-notifications → сохраняет в БД → шлёт в WebSocket
type KafkaNotificationsConsumer struct {
	brokers []string
	topic   string
	groupID string
	reader  *kafka.Reader
	db      *gorm.DB
	ctx     context.Context
	cancel  context.CancelFunc
}

// NewKafkaNotificationsConsumer создаёт consumer для kitchen-notifications
func NewKafkaNotificationsConsumer(brokers string, username, password, caCert string, db *gorm.DB) *KafkaNotificationsConsumer {
	brokerList := ParseKafkaBrokers(brokers)
	if len(brokerList) == 0 || db == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	dialer := CreateKafkaDialer(username, password, caCert)
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokerList,
		Topic:          kitchenNotificationsTopic,
		GroupID:        "kitchen-notifications-consumer",
		StartOffset:    kafka.FirstOffset,
		MinBytes:       1,
		MaxBytes:       10e6, // обязательно >= MinBytes (иначе panic: min > max)
		MaxWait:        2 * time.Second,
		Dialer:         dialer,
		SessionTimeout: 30 * time.Second,
		CommitInterval: 3 * time.Second,
	})
	return &KafkaNotificationsConsumer{
		brokers: brokerList,
		topic:   kitchenNotificationsTopic,
		groupID: "kitchen-notifications-consumer",
		reader:  reader,
		db:      db,
		ctx:     ctx,
		cancel:  cancel,
	}
}

// Start запускает consumer в горутине
func (c *KafkaNotificationsConsumer) Start() {
	if c == nil || c.reader == nil {
		return
	}
	go c.run()
	log.Printf("📡 Kafka Notifications Consumer started: topic=%s", kitchenNotificationsTopic)
}

// Stop останавливает consumer
func (c *KafkaNotificationsConsumer) Stop() {
	if c == nil {
		return
	}
	c.cancel()
	if c.reader != nil {
		_ = c.reader.Close()
	}
}

func (c *KafkaNotificationsConsumer) run() {
	for {
		select {
		case <-c.ctx.Done():
			return
		default:
		}
		msg, err := c.reader.ReadMessage(c.ctx)
		if err != nil {
			if c.ctx.Err() != nil {
				return
			}
			log.Printf("⚠️ KafkaNotificationsConsumer read error: %v", err)
			time.Sleep(2 * time.Second)
			continue
		}
		var kmsg KitchenNotificationMessage
		if err := json.Unmarshal(msg.Value, &kmsg); err != nil {
			log.Printf("⚠️ KafkaNotificationsConsumer unmarshal error: %v", err)
			continue
		}
		// Сохраняем в БД
		payload := models.JSONB(kmsg.Payload)
		if payload == nil {
			payload = models.JSONB{}
		}
		categoryCode := kmsg.CategoryCode
		if categoryCode == "" {
			categoryCode = models.NotificationCategoryTechnologist
		}
		rec := models.KitchenNotification{
			BranchID:     kmsg.BranchID,
			StationID:    kmsg.StationID,
			CategoryCode: categoryCode,
			Type:         kmsg.Type,
			Title:        kmsg.Title,
			Message:      kmsg.Message,
			Payload:      payload,
			IsRead:       false,
		}
		if err := c.db.Create(&rec).Error; err != nil {
			log.Printf("⚠️ KafkaNotificationsConsumer DB create error: %v", err)
		}
		// Отправляем в WebSocket для подключённых KDS
		out := map[string]interface{}{
			"id":            rec.ID,
			"branch_id":     rec.BranchID,
			"station_id":    rec.StationID,
			"category_code": rec.CategoryCode,
			"type":          rec.Type,
			"title":         rec.Title,
			"message":       rec.Message,
			"payload":       rec.Payload,
			"is_read":       rec.IsRead,
			"created_at":    rec.CreatedAt,
		}
		BroadcastERPUpdate("kitchen_notification", out)
		log.Printf("📬 Kitchen notification saved and broadcast: id=%s type=%s", rec.ID, rec.Type)
	}
}
