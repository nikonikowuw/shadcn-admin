package notification

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/google/uuid"

	"tianshu/server/internal/platform/ssebroker"
)

// SSEMessage represents a typed message delivered to connected SSE clients.
type SSEMessage = ssebroker.Message[Event]

// Subscription represents a live notification SSE stream with overflow resync tracking.
type Subscription = ssebroker.Subscription[Event]

// Broker wraps the shared PostgreSQL LISTEN/NOTIFY SSE broker with user/announcement filtering.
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
		return messageFromEvent(&ev), nil
	})
	return &Broker{hub: hub}
}

func messageFromEvent(ev *Event) SSEMessage {
	msgType := ev.Kind
	if msgType != "announcement" {
		msgType = "notification"
	}
	return SSEMessage{Type: msgType, Event: *ev}
}

// Subscribe registers a user-scoped SSE subscriber.
// Call Close on the returned subscription when the client disconnects.
func (b *Broker) Subscribe(userID uuid.UUID) *Subscription {
	return b.hub.Subscribe(func(msg SSEMessage) bool {
		return msg.Type != "notification" || msg.Event.UserID == userID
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

// Publish fans out a notification (to its owner) or announcement (to all subscribers) without blocking.
func (b *Broker) Publish(ev *Event) {
	if ev == nil {
		return
	}
	b.hub.Publish(messageFromEvent(ev))
}

// BroadcastResync signals all connected subscribers to re-fetch snapshots from REST.
func (b *Broker) BroadcastResync() {
	b.hub.BroadcastResync()
}

// Worker owns a dedicated pgx connection for LISTEN notifications_events with reconnect backoff.
func (b *Broker) Worker() func(ctx context.Context) {
	return b.hub.Worker()
}
