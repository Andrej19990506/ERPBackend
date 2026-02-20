package events

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/segmentio/kafka-go"
)

// Publisher публикует события в Kafka
type Publisher struct {
	writer *kafka.Writer
	topicPrefix string
}

// NewPublisher создает новый publisher
func NewPublisher(brokers []string, topicPrefix string) *Publisher {
	writer := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Balancer:     &kafka.LeastBytes{},
		RequiredAcks: kafka.RequireOne,
		Async:        false,
		WriteTimeout: 10 * time.Second,
	}

	return &Publisher{
		writer: writer,
		topicPrefix: topicPrefix,
	}
}

// Close закрывает соединение с Kafka
func (p *Publisher) Close() error {
	return p.writer.Close()
}

// Publish публикует событие в Kafka
func (p *Publisher) Publish(ctx context.Context, eventType string, payload interface{}) error {
	topic := p.topicPrefix + "." + eventType

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	message := kafka.Message{
		Key:   []byte(eventType),
		Value: payloadBytes,
		Time:  time.Now(),
		Headers: []kafka.Header{
			{Key: "event_type", Value: []byte(eventType)},
			{Key: "timestamp", Value: []byte(time.Now().UTC().Format(time.RFC3339))},
		},
	}

	if err := p.writer.WriteMessages(ctx, message); err != nil {
		log.Printf("❌ Failed to publish event %s to topic %s: %v", eventType, topic, err)
		return err
	}

	log.Printf("✅ Published event %s to topic %s", eventType, topic)
	return nil
}

