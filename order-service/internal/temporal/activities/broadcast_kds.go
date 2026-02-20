package activities

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"zephyrvpn/order-service/internal/models"
)

const KDSBroadcastChannel = "kds:broadcast"

// BroadcastToKDSActivity publishes order JSON to Redis channel kds:broadcast.
// The API process subscribes to this channel and calls GlobalHub.BroadcastMessage + BroadcastERPUpdate.
func (a *OrderActivities) BroadcastToKDSActivity(ctx context.Context, orderID string) error {
	if a == nil || a.Redis == nil {
		return fmt.Errorf("redis not configured")
	}
	r := a.Redis

	orderKey := fmt.Sprintf("erp:order:%s", orderID)
	orderBytes, err := r.GetBytes(orderKey)
	if err != nil {
		log.Printf("⚠️ Temporal BroadcastKDS: заказ %s не найден в Redis: %v", orderID, err)
		return nil // non-retryable: order might have been deleted
	}

	var order models.PizzaOrder
	if err := json.Unmarshal(orderBytes, &order); err != nil {
		return fmt.Errorf("unmarshal order: %w", err)
	}

	payload, _ := json.Marshal(order)
	if err := r.Publish(KDSBroadcastChannel, string(payload)); err != nil {
		return fmt.Errorf("publish kds broadcast: %w", err)
	}
	log.Printf("✅ Temporal BroadcastKDS: заказ %s отправлен в канал %s", orderID, KDSBroadcastChannel)
	return nil
}
