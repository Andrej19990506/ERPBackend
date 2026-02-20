package activities

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"google.golang.org/protobuf/proto"
	"zephyrvpn/order-service/internal/models"
	"zephyrvpn/order-service/internal/pb"
	"zephyrvpn/order-service/internal/utils"
)

// OrderActivities holds dependencies for order-related activities.
type OrderActivities struct {
	Redis *utils.RedisClient
}

// ActivateOrderActivity moves order from pending_slots to active in Redis (idempotent).
// Decrements erp:orders:pending, updates order status to "accepted" if was "pending".
func (a *OrderActivities) ActivateOrderActivity(ctx context.Context, orderID string) error {
	if a == nil || a.Redis == nil {
			return fmt.Errorf("redis not configured")
	}
	r := a.Redis

	orderKey := fmt.Sprintf("erp:order:%s", orderID)
	exists, _ := r.Exists(orderKey)
	if !exists {
		r.SRem("erp:orders:pending_slots", orderID)
		return nil
	}

	orderBytes, err := r.GetBytes(orderKey)
	var branchID string
	if err == nil && len(orderBytes) > 0 {
		var order models.PizzaOrder
		if json.Unmarshal(orderBytes, &order) == nil {
			branchID = order.BranchID
			// Idempotency: if already active in branch set (or global if no branch), skip
			activeKey := utils.ERPActiveSetKey(branchID)
			isActive, _ := r.SIsMember(activeKey, orderID)
			if isActive {
				r.SRem("erp:orders:pending_slots", orderID)
				return nil
			}
			if order.Status == "pending" {
				order.Status = "accepted"
				updated, _ := json.Marshal(order)
				_ = r.SetBytes(orderKey, updated, 24*time.Hour)
				log.Printf("✅ Temporal ActivateOrder: заказ %s статус обновлен на accepted", orderID)
			}
		} else {
			// Заказ из gRPC хранится в Redis как Protobuf — читаем branch_id оттуда
			pbOrder := &pb.PizzaOrder{}
			if proto.Unmarshal(orderBytes, pbOrder) == nil {
				branchID = pbOrder.GetBranchId()
				if branchID == "" && pbOrder.GetPickupLocationId() != "" {
					branchID = pbOrder.GetPickupLocationId()
					log.Printf("⚠️ Temporal ActivateOrder: заказ %s — branch_id пустой, используем pickup_location_id=%s", orderID, branchID)
				}
			}
		}
	}

	// Глобальный набор (обратная совместимость, GetOrdersBatch без branch_id)
	r.SAdd("erp:orders:active", orderID)
	// По филиалу — иначе KDS/планшет с branch_id не видит заказ (GetStationQueue, GetOrdersBatch?branch_id=)
	activeKey := utils.ERPActiveSetKey(branchID)
	r.SAdd(activeKey, orderID)
	r.Decrement("erp:orders:pending")
	r.SRem("erp:orders:pending_slots", orderID)
	log.Printf("✅ Temporal ActivateOrder: заказ %s добавлен в erp:orders:active и %s (branch_id заказа=%q — для KDS сравните с логом KDS_BRANCH: station branch_id)", orderID, activeKey, branchID)
	return nil
}
