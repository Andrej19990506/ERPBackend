package api

import (
	"log"

	"zephyrvpn/order-service/internal/temporal/activities"
	"zephyrvpn/order-service/internal/utils"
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
			// WebSocket broadcast вынесен в notification-service
			// TODO: Отправлять через notification-service когда он будет готов
			_ = payload
			// BroadcastERPUpdate вынесен в notification-service
		}
	}()
}
