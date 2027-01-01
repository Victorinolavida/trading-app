package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/victorinolavida/pkg/apperror"
)

// LiveTopic is where a user's live signals are published in process.
func LiveTopic(userID string) string { return "notifications.live." + userID }

// Signaler tells connected clients that a user's notifications changed.
type Signaler interface {
	Publish(topic string, body []byte)
}

// InProcess stores events handed over by a module of the same process. It is the
// counterpart of Consumer, which reads them from RabbitMQ.
type InProcess struct {
	store Store
	live  Signaler
}

func NewInProcess(store Store, live Signaler) *InProcess {
	return &InProcess{store: store, live: live}
}

// Receive returns once the notification is saved. Receiving an event again does
// nothing. An InvalidArgument error means that retrying cannot succeed.
func (c *InProcess) Receive(ctx context.Context, routingKey string, event []byte) error {
	// Only the validation shared with the broker uses the amqp type.
	n, err := decode(amqp.Delivery{RoutingKey: routingKey, Body: event}, "")
	if err != nil {
		return apperror.Wrap(apperror.InvalidArgument, "invalid notification event", err)
	}
	inserted, err := c.store.Save(ctx, n)
	if err != nil {
		return fmt.Errorf("save notification: %w", err)
	}
	if !inserted {
		return nil
	}
	// This signal is best effort; clients reconcile from the database on reconnect.
	body, err := json.Marshal(struct {
		ID        uuid.UUID `json:"id"`
		EventType string    `json:"event_type"`
	}{n.ID, n.EventType})
	if err != nil {
		slog.Warn("notification live signal failed", slog.Any("error", err))
		return nil
	}
	c.live.Publish(LiveTopic(n.UserID.String()), body)
	return nil
}
