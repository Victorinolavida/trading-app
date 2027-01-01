package rabbitmq

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/victorinolavida/notifications/internal/application/ports"
	recordnotification "github.com/victorinolavida/notifications/internal/application/usecases/record_notification"
	"github.com/victorinolavida/notifications/internal/domain"
)

// fakeRepo stores notifications by event id.
type fakeRepo struct {
	ports.NotificationRepository
	saved map[uuid.UUID]*domain.Notification
}

func (f *fakeRepo) Save(_ context.Context, n *domain.Notification) (bool, error) {
	f.saved[n.EventID()] = n
	return true, nil
}

type silentNotifier struct{}

func (silentNotifier) NotifyCreated(context.Context, *domain.Notification) error { return nil }

// orderEvent builds a valid message, as published by the orders service.
func orderEvent(t *testing.T, user, id uuid.UUID, eventType string) amqp.Delivery {
	t.Helper()
	key := "notifications.private." + user.String() + "." + eventType
	body, err := json.Marshal(map[string]any{
		"id": id, "type": key, "sequence": 1, "occurred_at": time.Now().UTC(),
		"payload": map[string]any{
			"schema_version": 1, "event_type": eventType, "user_id": user,
			"order": map[string]any{"id": uuid.New(), "security_id": uuid.New()},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return amqp.Delivery{Body: body, RoutingKey: key, Type: key, MessageId: id.String()}
}

func TestHandleValidatesRecipientAndRetryRoute(t *testing.T) {
	for _, tc := range []struct {
		name      string
		user      uuid.UUID
		eventType string
		change    func(*amqp.Delivery)
		valid     bool
	}{
		{"valid", uuid.New(), "order.created", func(*amqp.Delivery) {}, true},
		{"retried", uuid.New(), "order.created", func(d *amqp.Delivery) {
			d.RoutingKey, d.Headers = "queue", amqp.Table{"notification-retries": int32(1)}
		}, true},
		{"sent to the queue directly", uuid.New(), "order.created", func(d *amqp.Delivery) { d.RoutingKey = "queue" }, false},
		{"routed to another user", uuid.New(), "order.created", func(d *amqp.Delivery) {
			d.RoutingKey = "notifications.private." + uuid.NewString() + ".order.created"
		}, false},
		{"another message id", uuid.New(), "order.created", func(d *amqp.Delivery) { d.MessageId = uuid.NewString() }, false},
		{"not json", uuid.New(), "order.created", func(d *amqp.Delivery) { d.Body = []byte("nope") }, false},
		{"unknown event type", uuid.New(), "order.unknown", func(*amqp.Delivery) {}, false},
		{"no recipient", uuid.Nil, "order.created", func(*amqp.Delivery) {}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeRepo{saved: map[uuid.UUID]*domain.Notification{}}
			c := NewNotificationConsumer(nil, "exchange", "queue", recordnotification.New(repo, silentNotifier{}))
			id := uuid.New()
			d := orderEvent(t, tc.user, id, tc.eventType)
			tc.change(&d)
			err := c.handle(context.Background(), d)
			if !tc.valid {
				if err == nil || len(repo.saved) != 0 {
					t.Fatalf("accepted an invalid event: %v", err)
				}
				return
			}
			if err != nil || repo.saved[id] == nil || repo.saved[id].UserID() != tc.user {
				t.Fatalf("saved %v: %v", repo.saved, err)
			}
		})
	}
}
