package asynctask

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/google/uuid"

	"tianshu/server/internal/platform/ssebroker"
)

// SSEMessage represents a typed message delivered to connected SSE clients.
type SSEMessage = ssebroker.Message[Event]

// Subscription represents a live task SSE stream with overflow resync tracking.
type Subscription = ssebroker.Subscription[Event]

// Broker wraps the shared PostgreSQL LISTEN/NOTIFY SSE broker with task ownership filtering.
type Broker struct {
	hub *ssebroker.Broker[Event]
}

// NewBroker constructs an SSE event broker backed by PostgreSQL LISTEN/NOTIFY.
func NewBroker(dsn string, log *slog.Logger) *Broker {
	hub := ssebroker.New(dsn, NotifyChannel, log, func(payload []byte) (SSEMessage, error) {
		var ev Event
		if err := json.Unmarshal(payload, &ev); err != nil {
			return SSEMessage{}, err
		}
		return SSEMessage{Type: "task", Event: ev}, nil
	})
	return &Broker{hub: hub}
}

// Subscribe registers an SSE subscriber filtered by ownership or global read permission.
// Call Close on the returned subscription when the client disconnects.
func (b *Broker) Subscribe(userID uuid.UUID, canReadAll bool) *Subscription {
	return b.hub.Subscribe(func(msg SSEMessage) bool {
		return canReadAll || (msg.Event.CreatedBy != nil && *msg.Event.CreatedBy == userID)
	})
}

// Close closes all active SSE subscriber channels so HTTP shutdown returns promptly.
func (b *Broker) Close() {
	b.hub.Close()
}

// SubscriberCount reports the number of active SSE subscribers for metrics gauges.
func (b *Broker) SubscriberCount() int {
	return b.hub.SubscriberCount()
}

// Publish fans out a task event to authorized local subscribers without blocking.
func (b *Broker) Publish(ev *Event) {
	if ev == nil {
		return
	}
	b.hub.Publish(SSEMessage{Type: "task", Event: *ev})
}

// BroadcastResync signals all connected subscribers to re-fetch snapshots from REST.
func (b *Broker) BroadcastResync() {
	b.hub.BroadcastResync()
}

// Worker returns a managed background loop that listens on NotifyChannel with reconnect backoff.
func (b *Broker) Worker() func(ctx context.Context) {
	return b.hub.Worker()
}
