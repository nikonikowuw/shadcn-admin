package asynctask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SSEMessage represents a typed message delivered to connected SSE clients.
type SSEMessage struct {
	Type  string // "task" or "resync"
	Event Event
}

type subscriber struct {
	userID     uuid.UUID
	canReadAll bool
	ch         chan SSEMessage
}

// Broker maintains one dedicated PostgreSQL LISTEN connection per server instance
// and fans out compact task events to authorized in-process SSE subscribers.
type Broker struct {
	dsn string
	log *slog.Logger

	mu     sync.RWMutex
	subs   map[uint64]*subscriber
	seq    uint64
	closed bool
}

// NewBroker constructs an SSE event broker backed by PostgreSQL LISTEN/NOTIFY.
func NewBroker(dsn string, log *slog.Logger) *Broker {
	if log == nil {
		log = slog.Default()
	}
	return &Broker{
		dsn:  dsn,
		log:  log,
		subs: make(map[uint64]*subscriber),
	}
}

// Subscribe registers an SSE subscriber filtered by ownership or global read permission.
// Call the returned cancel function when the client disconnects.
func (b *Broker) Subscribe(userID uuid.UUID, canReadAll bool) (events <-chan SSEMessage, unsubscribe func()) {
	ch := make(chan SSEMessage, 32)
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		close(ch)
		return ch, func() {}
	}
	b.seq++
	id := b.seq
	b.subs[id] = &subscriber{
		userID:     userID,
		canReadAll: canReadAll,
		ch:         ch,
	}
	b.mu.Unlock()

	unsubscribe = func() {
		b.mu.Lock()
		if sub, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(sub.ch)
		}
		b.mu.Unlock()
	}
	return ch, unsubscribe
}

// Close closes all active SSE subscriber channels and prevents future subscriptions
// so http.Server.Shutdown can return promptly during graceful shutdown.
func (b *Broker) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	for id, sub := range b.subs {
		delete(b.subs, id)
		close(sub.ch)
	}
	b.mu.Unlock()
}

// Publish fans out a task event to authorized local subscribers without blocking.
func (b *Broker) Publish(ev *Event) {
	msg := SSEMessage{Type: "task", Event: *ev}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, sub := range b.subs {
		if !sub.canReadAll && sub.userID != ev.CreatedBy {
			continue
		}
		select {
		case sub.ch <- msg:
		default:
			// Drop overflow on slow consumers; client reconciles on next resync/reconnect.
		}
	}
}

// BroadcastResync signals all connected subscribers to re-fetch snapshots from REST.
func (b *Broker) BroadcastResync() {
	msg := SSEMessage{Type: "resync"}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, sub := range b.subs {
		select {
		case sub.ch <- msg:
		default:
		}
	}
}

// Worker returns a managed background loop that owns a dedicated pgx connection
// for LISTEN async_tasks_events with reconnect backoff.
func (b *Broker) Worker() func(ctx context.Context) {
	return func(ctx context.Context) {
		if b.dsn == "" {
			<-ctx.Done()
			return
		}

		const (
			minBackoff     = 500 * time.Millisecond
			maxBackoff     = 10 * time.Second
			healthyResetAt = 30 * time.Second
		)

		backoff := minBackoff
		connectedOnce := false
		for {
			if ctx.Err() != nil {
				return
			}
			startedAt := time.Now()
			err := b.listenLoop(ctx, connectedOnce)
			if ctx.Err() != nil {
				return
			}
			if time.Since(startedAt) >= healthyResetAt {
				backoff = minBackoff
			}
			connectedOnce = true
			b.log.WarnContext(ctx, "asynctask LISTEN connection dropped; reconnecting",
				slog.Any("error", err),
				slog.Duration("backoff", backoff),
			)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < maxBackoff {
				backoff *= 2
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
			}
		}
	}
}

func (b *Broker) listenLoop(ctx context.Context, isReconnect bool) error {
	conn, err := pgx.Connect(ctx, b.dsn)
	if err != nil {
		return fmt.Errorf("connect listener: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		if closeErr := conn.Close(closeCtx); closeErr != nil {
			b.log.DebugContext(closeCtx, "close listener connection", slog.Any("error", closeErr))
		}
	}()

	if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{NotifyChannel}.Sanitize()); err != nil {
		return fmt.Errorf("listen %s: %w", NotifyChannel, err)
	}

	if isReconnect {
		// Notify clients after recovering from a gap because NOTIFY is non-persistent.
		b.BroadcastResync()
	}

	for {
		notification, err := conn.WaitForNotification(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("wait for notification: %w", err)
		}
		var ev Event
		if err := json.Unmarshal([]byte(notification.Payload), &ev); err != nil {
			b.log.WarnContext(ctx, "ignore malformed task notification", slog.Any("error", err))
			continue
		}
		b.Publish(&ev)
	}
}
