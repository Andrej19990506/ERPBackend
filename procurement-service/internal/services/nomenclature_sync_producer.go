package services

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/segmentio/kafka-go"
)

const NomenclatureSyncTopic = "nomenclature-sync-events"

// NomenclatureSyncEvent представляет событие синхронизации номенклатуры
type NomenclatureSyncEvent struct {
	EventType      string  `json:"event_type"`       // "create" или "update"
	CatalogItemID  string  `json:"catalog_item_id"`  // ID товара в каталоге поставщиков
	ItemName       string  `json:"item_name"`        // Название товара
	CategoryID     *string `json:"category_id"`       // ID категории
	BaseUnit       string  `json:"base_unit"`        // Базовая единица
	InboundUnit    string  `json:"inbound_unit"`      // Единица закупки
	InboundUnitDisplay string `json:"inbound_unit_display"` // Отображаемая единица
	ProductionUnit string  `json:"production_unit"`   // Единица производства
	ConversionFactor float64 `json:"conversion_factor"` // Коэффициент конвертации
	CostPrice      float64 `json:"cost_price"`        // Себестоимость
	IsActive       bool    `json:"is_active"`         // Активен ли
	Timestamp      string  `json:"timestamp"`          // Время события
}

// NomenclatureSyncProducer отправляет события синхронизации в Kafka
type NomenclatureSyncProducer struct {
	writer *kafka.Writer
}

// NewNomenclatureSyncProducer создает новый producer для синхронизации номенклатуры
func NewNomenclatureSyncProducer(kafkaBrokers string) *NomenclatureSyncProducer {
	if kafkaBrokers == "" {
		log.Println("⚠️ Kafka brokers не указаны, синхронизация через Kafka отключена")
		return &NomenclatureSyncProducer{writer: nil}
	}

	brokers := strings.Split(kafkaBrokers, ",")
	for i := range brokers {
		brokers[i] = strings.TrimSpace(brokers[i])
	}

	writer := &kafka.Writer{
		Addr:        kafka.TCP(brokers[0]),
		Topic:       NomenclatureSyncTopic,
		Balancer:    &kafka.LeastBytes{},
		Compression: kafka.Lz4,
		WriteTimeout: 10 * time.Second,
		RequiredAcks: kafka.RequireOne, // Ждем подтверждения от одного брокера
	}

	log.Printf("✅ Kafka producer для синхронизации номенклатуры инициализирован (topic: %s)", NomenclatureSyncTopic)
	return &NomenclatureSyncProducer{writer: writer}
}

// PublishCreateEvent отправляет событие создания товара в номенклатуре
func (p *NomenclatureSyncProducer) PublishCreateEvent(ctx context.Context, event *NomenclatureSyncEvent) error {
	if p.writer == nil {
		log.Println("⚠️ Kafka writer не инициализирован, событие не отправлено")
		return nil // Не падаем, если Kafka недоступен
	}

	event.EventType = "create"
	event.Timestamp = time.Now().Format(time.RFC3339)

	eventBytes, err := json.Marshal(event)
	if err != nil {
		return err
	}

	msg := kafka.Message{
		Key:   []byte(event.CatalogItemID), // Используем ID каталога как ключ
		Value: eventBytes,
		Time:  time.Now(),
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		log.Printf("⚠️ Ошибка отправки события создания в Kafka: %v", err)
		return err
	}

	log.Printf("✅ Событие создания номенклатуры отправлено в Kafka (catalog_item_id: %s)", event.CatalogItemID)
	return nil
}

// PublishUpdateEvent отправляет событие обновления товара в номенклатуре
func (p *NomenclatureSyncProducer) PublishUpdateEvent(ctx context.Context, event *NomenclatureSyncEvent) error {
	if p.writer == nil {
		log.Println("⚠️ Kafka writer не инициализирован, событие не отправлено")
		return nil // Не падаем, если Kafka недоступен
	}

	event.EventType = "update"
	event.Timestamp = time.Now().Format(time.RFC3339)

	eventBytes, err := json.Marshal(event)
	if err != nil {
		return err
	}

	msg := kafka.Message{
		Key:   []byte(event.CatalogItemID),
		Value: eventBytes,
		Time:  time.Now(),
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		log.Printf("⚠️ Ошибка отправки события обновления в Kafka: %v", err)
		return err
	}

	log.Printf("✅ Событие обновления номенклатуры отправлено в Kafka (catalog_item_id: %s)", event.CatalogItemID)
	return nil
}

// Close закрывает Kafka writer
func (p *NomenclatureSyncProducer) Close() error {
	if p.writer != nil {
		return p.writer.Close()
	}
	return nil
}

