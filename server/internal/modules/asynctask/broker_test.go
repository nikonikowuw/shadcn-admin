package asynctask

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBrokerAuthorizationAndResync(t *testing.T) {
	broker := NewBroker("", nil)

	ownerID := uuid.New()
	otherID := uuid.New()
	adminID := uuid.New()

	ownerSub := broker.Subscribe(ownerID, false)
	defer ownerSub.Close()
	otherSub := broker.Subscribe(otherID, false)
	defer otherSub.Close()
	adminSub := broker.Subscribe(adminID, true)
	defer adminSub.Close()

	ev := Event{
		ID:        uuid.New(),
		TaskType:  "test.job",
		Status:    StatusRunning,
		Progress:  40,
		CreatedBy: &ownerID,
		UpdatedAt: time.Now().UTC(),
	}
	broker.Publish(&ev)

	select {
	case msg := <-ownerSub.Events:
		if msg.Type != "task" || msg.Event.ID != ev.ID {
			t.Fatalf("owner got unexpected msg: %+v", msg)
		}
	default:
		t.Fatal("expected owner to receive own event")
	}

	select {
	case msg := <-adminSub.Events:
		if msg.Type != "task" || msg.Event.ID != ev.ID {
			t.Fatalf("admin got unexpected msg: %+v", msg)
		}
	default:
		t.Fatal("expected admin to receive event")
	}

	select {
	case msg := <-otherSub.Events:
		t.Fatalf("other user should not receive owner event, got %+v", msg)
	default:
	}

	broker.BroadcastResync()
	for name, ch := range map[string]<-chan SSEMessage{
		"owner": ownerSub.Events,
		"other": otherSub.Events,
		"admin": adminSub.Events,
	} {
		select {
		case msg := <-ch:
			if msg.Type != "resync" {
				t.Fatalf("%s expected resync, got %+v", name, msg)
			}
		default:
			t.Fatalf("expected %s to receive resync", name)
		}
	}

	// Overflow marks the slow subscriber dirty so SSE emits resync instead of silently drifting.
	for range 40 {
		broker.Publish(&ev)
	}
	if !ownerSub.TakeResync() {
		t.Fatal("expected slow owner subscriber to be flagged for resync after overflow")
	}
}
