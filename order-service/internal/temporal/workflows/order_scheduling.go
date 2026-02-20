package workflows

import (
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"zephyrvpn/order-service/internal/temporal/types"
)

const (
	OrderSchedulingWorkflowName = "OrderSchedulingWorkflow"
	ActivateOrderActivityName   = "ActivateOrderActivity"
	BroadcastKDSActivityName    = "BroadcastToKDSActivity"
)

// OrderSchedulingWorkflow waits until order.VisibleAt, then activates the order in Redis
// and broadcasts to KDS tablets. Survives restarts; use workflow.Cancel for order cancellation.
func OrderSchedulingWorkflow(ctx workflow.Context, input types.OrderInput) error {
	visibleAt, err := time.Parse(time.RFC3339, input.VisibleAt)
	if err != nil {
		return err
	}

	// Wait until visibility time (durable sleep; workflow can be replayed after restart)
	now := workflow.Now(ctx)
	if visibleAt.After(now) {
		workflow.Sleep(ctx, visibleAt.Sub(now))
	}

	// Activity: move from pending to active in Redis (idempotent)
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts:        5,
			InitialInterval:        time.Second,
			BackoffCoefficient:     2,
			NonRetryableErrorTypes: []string{"OrderCancelled"},
		},
	}
	ctxAct := workflow.WithActivityOptions(ctx, ao)

	if err := workflow.ExecuteActivity(ctxAct, ActivateOrderActivityName, input.OrderID).Get(ctx, nil); err != nil {
		return err
	}

	// Activity: broadcast to KDS (Redis pub/sub; API subscribes and sends to WebSocket)
	if err := workflow.ExecuteActivity(ctxAct, BroadcastKDSActivityName, input.OrderID).Get(ctx, nil); err != nil {
		return err
	}

	return nil
}
