package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/segmentio/kafka-go"
	"zephyrvpn/organization-service/internal/models"
)

// BranchEvent представляет событие о филиале
type BranchEvent struct {
	EventType string          `json:"event_type"` // "branch.closed", "branch.opened"
	BranchID  string          `json:"branch_id"`
	Branch    *models.Branch `json:"branch,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Timestamp string          `json:"timestamp"`
}

// Producer управляет публикацией событий в Kafka
type Producer struct {
	writer *kafka.Writer
}

// NewProducer создает новый Kafka producer
func NewProducer(brokers []string, dialer *kafka.Dialer) *Producer {
	// Используем первый брокер как bootstrap (как в order-service)
	bootstrapAddr := brokers[0]
	
	writer := &kafka.Writer{
		Addr:                   kafka.TCP(bootstrapAddr),
		Balancer:               &kafka.LeastBytes{},
		Async:                  true,
		AllowAutoTopicCreation: true,
	}

	// Если dialer указан, используем его для Transport (если поддерживается)
	// В противном случае Writer будет использовать стандартное соединение
	_ = dialer // Пока не используется напрямую в Writer

	return &Producer{
		writer: writer,
	}
}

// PublishBranchClosed публикует событие о закрытии филиала
func (p *Producer) PublishBranchClosed(ctx context.Context, branch *models.Branch, reason string) error {
	if p.writer == nil {
		return fmt.Errorf("kafka writer not initialized")
	}

	event := BranchEvent{
		EventType: "branch.closed",
		BranchID:  branch.ID,
		Branch:    branch,
		Reason:    reason,
		Timestamp: branch.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	message := kafka.Message{
		Topic: "organization.branch.closed",
		Key:   []byte(branch.ID),
		Value: data,
	}

	if err := p.writer.WriteMessages(ctx, message); err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	log.Printf("📢 Published branch.closed event for branch %s (reason: %s)", branch.ID, reason)
	return nil
}

// PublishBranchOpened публикует событие об открытии филиала
func (p *Producer) PublishBranchOpened(ctx context.Context, branch *models.Branch) error {
	if p.writer == nil {
		return fmt.Errorf("kafka writer not initialized")
	}

	event := BranchEvent{
		EventType: "branch.opened",
		BranchID:  branch.ID,
		Branch:    branch,
		Timestamp: branch.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	message := kafka.Message{
		Topic: "organization.branch.opened",
		Key:   []byte(branch.ID),
		Value: data,
	}

	if err := p.writer.WriteMessages(ctx, message); err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	log.Printf("📢 Published branch.opened event for branch %s", branch.ID)
	return nil
}

// Close закрывает producer
func (p *Producer) Close() error {
	if p.writer != nil {
		return p.writer.Close()
	}
	return nil
}

