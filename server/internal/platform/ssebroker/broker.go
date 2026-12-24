// Package ssebroker provides a PostgreSQL LISTEN/NOTIFY-backed in-process SSE hub
// with reconnect backoff, subscriber filtering, and overflow resync signaling.
package ssebroker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// MessageTypeResync instructs SSE clients to re-fetch authoritative state over REST.
	MessageTypeResync = "resync"
	defaultBufferSize = 32
)

// Message represents a typed SSE payload delivered to subscribers.
type Message[T any] struct {
	Type  string
	Event T
}

// Subscription holds a live SSE message stream and overflow resync state.
type Subscription[T any] struct {
	Events <-chan Message[T]
	dirty  *atomic.Bool
	unsub  func()
}

// TakeResync reports whether any event was dropped since the last check and clears the flag.
func (s *Subscription[T]) TakeResync() bool {
	return s != nil && s.dirty != nil && s.dirty.Swap(false)
}

// Close removes the subscriber and closes its Events channel.
func (s *Subscription[T]) Close() {
	if s != nil && s.unsub != nil {
		s.unsub()
	}
}

type subscriber[T any] struct {
	allow func(Message[T]) bool
	ch    chan Message[T]
	dirty atomic.Bool
}

// Broker maintains one dedicated PostgreSQL LISTEN connection per server instance
// and fans out decoded events to authorized local SSE subscribers.
type Broker[T any] struct {
	dsn     string
	channel string
	log     *slog.Logger
	decode  func(payload []byte) (Message[T], error)

	mu     sync.RWMutex
	subs   map[uint64]*subscriber[T]
	seq    uint64
	closed bool
}

// New constructs a PostgreSQL LISTEN/NOTIFY SSE broker for channel.
func New[T any](
	dsn string,
	channel string,
	log *slog.Logger,
	decode func(payload []byte) (Message[T], error),
) *Broker[T] {
	if log == nil {
		log = slog.Default()
	}
	return &Broker[T]{
		dsn:     dsn,
		channel: channel,
		log:     log,
		decode:  decode,
		subs:    make(map[uint64]*subscriber[T]),
	}
}

// Subscribe registers a subscriber receiving messages for which allow returns true.
// A nil allow function receives all published messages.
func (b *Broker[T]) Subscribe(allow func(Message[T]) bool) *Subscription[T] {
	ch := make(chan Message[T], defaultBufferSize)
	sub := &subscriber[T]{
		allow: allow,
		ch:    ch,
	}

	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		close(ch)
		return &Subscription[T]{
			Events: ch,
			dirty:  &sub.dirty,
			unsub:  func() {},
		}
	}
	b.seq++
	id := b.seq
	b.subs[id] = sub
	b.mu.Unlock()

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			b.mu.Lock()
			if existing, ok := b.subs[id]; ok {
				delete(b.subs, id)
				close(existing.ch)
			}
			b.mu.Unlock()
		})
	}
	return &Subscription[T]{
		Events: ch,
		dirty:  &sub.dirty,
		unsub:  unsub,
	}
}

// SubscriberCount reports the number of active SSE subscribers for metrics gauges.
func (b *Broker[T]) SubscriberCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.subs)
}

// Close closes all active subscriber channels and rejects future subscriptions
// so http.Server.Shutdown returns promptly during graceful shutdown.
func (b *Broker[T]) Close() {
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

// Publish fans out msg to authorized subscribers without blocking.
// When a slow subscriber's buffer is full, it is flagged dirty so the SSE loop emits resync.
func (b *Broker[T]) Publish(msg Message[T]) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, sub := range b.subs {
		if sub.allow != nil && !sub.allow(msg) {
			continue
		}
		select {
		case sub.ch <- msg:
		default:
			sub.dirty.Store(true)
		}
	}
}

// BroadcastResync signals all connected subscribers to re-fetch snapshots from REST.
func (b *Broker[T]) BroadcastResync() {
	msg := Message[T]{Type: MessageTypeResync}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, sub := range b.subs {
		select {
		case sub.ch <- msg:
		default:
			sub.dirty.Store(true)
		}
	}
}

// Worker returns a managed background loop that owns a dedicated pgx connection
// for LISTEN with reconnect backoff and post-reconnect resync broadcasts.
func (b *Broker[T]) Worker() func(ctx context.Context) {
	return func(ctx context.Context) {
		if b.dsn == "" || b.channel == "" {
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
			b.log.WarnContext(ctx, "pg LISTEN connection dropped; reconnecting",
				slog.String("channel", b.channel),
				slog.Any("error", err),
				slog.Duration("backoff", backoff),
			)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, maxBackoff)
		}
	}
}

func (b *Broker[T]) listenLoop(ctx context.Context, isReconnect bool) error {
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

	if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{b.channel}.Sanitize()); err != nil {
		return fmt.Errorf("listen %s: %w", b.channel, err)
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
		if b.decode == nil {
			continue
		}
		msg, err := b.decode([]byte(notification.Payload))
		if err != nil {
			b.log.WarnContext(ctx, "ignore malformed pg notification",
				slog.String("channel", b.channel),
				slog.Any("error", err),
			)
			continue
		}
		b.Publish(msg)
	}
}

// StreamSSE writes an HTTP Server-Sent Events stream from subscribe until the client
// disconnects or the subscription closes. A nil subscribe keeps the stream open with
// keepalives only. prepare optionally transforms each event before JSON encoding.
func StreamSSE[T any](
	w http.ResponseWriter,
	r *http.Request,
	log *slog.Logger,
	heartbeat time.Duration,
	subscribe func() *Subscription[T],
	prepare func(T) T,
) {
	if log == nil {
		log = slog.Default()
	}
	// Use ResponseController instead of w.(http.Flusher) because middleware may wrap ResponseWriter.
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		log.DebugContext(r.Context(), "could not clear write deadline for sse", slog.Any("error", err))
	}

	// Subscribe before announcing readiness so the first event cannot land in between.
	var sub *Subscription[T]
	if subscribe != nil {
		sub = subscribe()
		defer sub.Close()
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	if _, writeErr := fmt.Fprint(w, ": connected\n\n"); writeErr != nil {
		return
	}
	if flushErr := rc.Flush(); flushErr != nil {
		if errors.Is(flushErr, http.ErrNotSupported) {
			log.WarnContext(r.Context(), "response writer does not support flushing for sse", slog.Any("error", flushErr))
		}
		return
	}

	if sub == nil {
		<-r.Context().Done()
		return
	}

	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()

	writeResync := func() bool {
		if _, writeErr := fmt.Fprint(w, "event: resync\ndata: {}\n\n"); writeErr != nil {
			return false
		}
		return rc.Flush() == nil
	}

	for {
		if sub.TakeResync() && !writeResync() {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if sub.TakeResync() {
				if !writeResync() {
					return
				}
				continue
			}
			if _, writeErr := fmt.Fprint(w, ": keepalive\n\n"); writeErr != nil {
				return
			}
			if flushErr := rc.Flush(); flushErr != nil {
				return
			}
		case msg, open := <-sub.Events:
			if !open {
				return
			}
			if msg.Type == MessageTypeResync {
				if !writeResync() {
					return
				}
				continue
			}
			ev := msg.Event
			if prepare != nil {
				ev = prepare(ev)
			}
			data, marshalErr := json.Marshal(ev)
			if marshalErr != nil {
				continue
			}
			if _, writeErr := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", msg.Type, data); writeErr != nil {
				return
			}
			if flushErr := rc.Flush(); flushErr != nil {
				return
			}
		}
	}
}
