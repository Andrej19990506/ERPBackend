package types

// OrderInput is the serializable input for OrderSchedulingWorkflow.
// VisibleAt is RFC3339 so workflow sleep is deterministic.
type OrderInput struct {
	OrderID   string `json:"order_id"`
	VisibleAt string `json:"visible_at"` // RFC3339
}
