package notification

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBrokerUserIsolationAndBroadcast(t *testing.T) {
	broker := NewBroker("", nil)
	defer broker.Close()

	userA := uuid.New()
	userB := uuid.New()

	subA := broker.Subscribe(userA)
	defer subA.Close()
	subB := broker.Subscribe(userB)
	defer subB.Close()

	broker.Publish(&Event{
		Kind:           "notification",
		UserID:         userA,
		NotificationID: uuid.New(),
		Action:         "created",
	})

	select {
	case msg := <-subA.Events:
		if msg.Type != "notification" || msg.Event.UserID != userA {
			t.Fatalf("unexpected message for userA: %+v", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("expected notification for userA")
	}

	select {
	case msg := <-subB.Events:
		t.Fatalf("userB should not receive userA notification, got %+v", msg)
	case <-time.After(50 * time.Millisecond):
	}

	annID := uuid.New()
	broker.Publish(&Event{
		Kind:           "announcement",
		AnnouncementID: annID,
		Action:         "created",
	})

	for name, ch := range map[string]<-chan SSEMessage{"userA": subA.Events, "userB": subB.Events} {
		select {
		case msg := <-ch:
			if msg.Type != "announcement" || msg.Event.AnnouncementID != annID {
				t.Fatalf("unexpected announcement message for %s: %+v", name, msg)
			}
		case <-time.After(time.Second):
			t.Fatalf("expected announcement broadcast for %s", name)
		}
	}
}

func TestBrokerCloseUnblocksSubscribers(t *testing.T) {
	broker := NewBroker("", nil)
	sub := broker.Subscribe(uuid.New())
	broker.Close()

	select {
	case _, open := <-sub.Events:
		if open {
			t.Fatal("expected subscriber channel to be closed")
		}
	case <-time.After(time.Second):
		t.Fatal("expected subscriber channel close promptly")
	}
}
