package ssebroker

import (
	"testing"
	"time"
)

func TestBrokerOverflowMarksDirtyAndCloseUnblocks(t *testing.T) {
	broker := New[int]("", "", nil, nil)
	sub := broker.Subscribe(func(msg Message[int]) bool { return msg.Event%2 == 0 })
	defer sub.Close()

	// Odd event filtered out.
	broker.Publish(Message[int]{Type: "item", Event: 1})
	if sub.TakeResync() {
		t.Fatal("filtered event must not mark dirty")
	}

	// Fill the 32-slot buffer completely without reading.
	for i := 0; i < defaultBufferSize; i++ {
		broker.Publish(Message[int]{Type: "item", Event: i * 2})
	}
	if sub.TakeResync() {
		t.Fatal("exact buffer fill should not mark dirty")
	}

	// One more event overflows and flags resync.
	broker.Publish(Message[int]{Type: "item", Event: 100})
	if !sub.TakeResync() {
		t.Fatal("expected overflow to set resync flag")
	}
	if sub.TakeResync() {
		t.Fatal("expected TakeResync to clear flag")
	}

	// Overflowing BroadcastResync also sets dirty flag.
	broker.BroadcastResync()
	if !sub.TakeResync() {
		t.Fatal("expected overflowed BroadcastResync to set resync flag")
	}

	broker.Close()
	for range defaultBufferSize {
		<-sub.Events
	}
	select {
	case _, open := <-sub.Events:
		if open {
			t.Fatal("expected Events channel to close after broker.Close()")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for closed Events channel")
	}

	// Idempotent Close on subscription after broker close.
	sub.Close()
}
