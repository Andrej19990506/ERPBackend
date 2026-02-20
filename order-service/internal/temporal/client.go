package temporal

import (
	"context"
	"fmt"
	"log"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"zephyrvpn/order-service/internal/temporal/activities"
	"zephyrvpn/order-service/internal/temporal/types"
	"zephyrvpn/order-service/internal/temporal/workflows"
)

// Client wraps Temporal client and starts workflows.
type Client struct {
	client client.Client
	cfg    ClientConfig
}

// ClientConfig for Temporal connection.
type ClientConfig struct {
	Host      string
	Namespace string
	TaskQueue string
}

// NewClient creates a Temporal client. Host e.g. "temporal:7233" or "localhost:7233".
func NewClient(cfg ClientConfig) (*Client, error) {
	if cfg.Host == "" {
		return nil, fmt.Errorf("temporal host is required")
	}
	if cfg.Namespace == "" {
		cfg.Namespace = "default"
	}
	if cfg.TaskQueue == "" {
		cfg.TaskQueue = "pizza-orders"
	}

	c, err := client.Dial(client.Options{
		HostPort:  cfg.Host,
		Namespace: cfg.Namespace,
	})
	if err != nil {
		return nil, fmt.Errorf("temporal dial: %w", err)
	}

	return &Client{client: c, cfg: cfg}, nil
}

// StartOrderSchedulingWorkflow starts a workflow that will activate the order at VisibleAt.
// Workflow ID = order ID for deduplication. Returns error if Temporal is unavailable or start fails.
func (c *Client) StartOrderSchedulingWorkflow(ctx context.Context, input types.OrderInput) (client.WorkflowRun, error) {
	opts := client.StartWorkflowOptions{
		ID:        input.OrderID,
		TaskQueue: c.cfg.TaskQueue,
		// Allow long sleep (up to 24h); workflow runs until visible_at
		WorkflowExecutionTimeout: 0, // no limit
		WorkflowRunTimeout:       0,
	}
	run, err := c.client.ExecuteWorkflow(ctx, opts, workflows.OrderSchedulingWorkflow, input)
	if err != nil {
		return nil, err
	}
	log.Printf("✅ Temporal: запущен workflow OrderScheduling для заказа %s (visible_at=%s)", input.OrderID, input.VisibleAt)
	return run, nil
}

// CancelOrderWorkflow cancels the scheduling workflow for an order (e.g. order cancelled before visible_at).
func (c *Client) CancelOrderWorkflow(ctx context.Context, orderID string) error {
	err := c.client.CancelWorkflow(ctx, orderID, "")
	if err != nil {
		return fmt.Errorf("cancel workflow %s: %w", orderID, err)
	}
	log.Printf("✅ Temporal: workflow заказа %s отменен", orderID)
	return nil
}

// Close closes the Temporal client.
func (c *Client) Close() {
	c.client.Close()
}

// NewWorker creates a worker that runs OrderSchedulingWorkflow and order activities.
func NewWorker(c *Client, orderActivities *activities.OrderActivities) worker.Worker {
	w := worker.New(c.client, c.cfg.TaskQueue, worker.Options{})
	w.RegisterWorkflow(workflows.OrderSchedulingWorkflow)
	w.RegisterActivity(orderActivities)
	return w
}
