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

	ownerCh, unsubOwner := broker.Subscribe(ownerID, false)
	defer unsubOwner()
	otherCh, unsubOther := broker.Subscribe(otherID, false)
	defer unsubOther()
	adminCh, unsubAdmin := broker.Subscribe(adminID, true)
	defer unsubAdmin()

	ev := Event{
		ID:        uuid.New(),
		TaskType:  "test.job",
		Status:    StatusRunning,
		Progress:  40,
		CreatedBy: ownerID,
		UpdatedAt: time.Now().UTC(),
	}
	broker.Publish(&ev)

	select {
	case msg := <-ownerCh:
		if msg.Type != "task" || msg.Event.ID != ev.ID {
			t.Fatalf("owner got unexpected msg: %+v", msg)
		}
	default:
		t.Fatal("expected owner to receive own event")
	}

	select {
	case msg := <-adminCh:
		if msg.Type != "task" || msg.Event.ID != ev.ID {
			t.Fatalf("admin got unexpected msg: %+v", msg)
		}
	default:
		t.Fatal("expected admin to receive event")
	}

	select {
	case msg := <-otherCh:
		t.Fatalf("other user should not receive owner event, got %+v", msg)
	default:
	}

	broker.BroadcastResync()
	for name, ch := range map[string]<-chan SSEMessage{
		"owner": ownerCh,
		"other": otherCh,
		"admin": adminCh,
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
}
