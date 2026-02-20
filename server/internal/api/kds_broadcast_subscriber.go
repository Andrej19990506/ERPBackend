package api

import (
	"encoding/json"
	"log"

	"zephyrvpn/server/internal/models"
	"zephyrvpn/server/internal/temporal/activities"
	"zephyrvpn/server/internal/utils"
)

// StartKDSBroadcastSubscriber subscribes to Redis channel kds:broadcast (used by Temporal worker)
// and forwards messages to GlobalHub and BroadcastERPUpdate. Call once at startup when Redis is available.
func StartKDSBroadcastSubscriber(redisUtil *utils.RedisClient) {
	if redisUtil == nil {
		return
	}
	ch, closeFn := redisUtil.Subscribe(activities.KDSBroadcastChannel)
	go func() {
		defer closeFn()
		log.Printf("📡 KDS broadcast subscriber: подписка на канал %s", activities.KDSBroadcastChannel)
		for msg := range ch {
			if msg == nil {
				continue
			}
			payload := []byte(msg.Payload)
			GlobalHub.BroadcastMessage(payload)
			var order models.PizzaOrder
			if json.Unmarshal(payload, &order) == nil {
				BroadcastERPUpdate("new_order", map[string]interface{}{
					"order_id":   order.ID,
					"display_id": order.DisplayID,
					"message":    "Заказ готов к приготовлению",
				})
			}
		}
	}()
}
