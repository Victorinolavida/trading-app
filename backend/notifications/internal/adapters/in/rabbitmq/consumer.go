package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	recordnotification "github.com/victorinolavida/notifications/internal/application/usecases/record_notification"
	"github.com/victorinolavida/notifications/internal/domainerrors"
	broker "github.com/victorinolavida/pkg/broker/rabbitmq"
	"github.com/victorinolavida/pkg/config"
)

const (
	routingPrefix = "notifications.private."
	routingKey    = routingPrefix + "*.order.*"
	retryHeader   = "notification-retries"
	schemaVersion = 1
)

var errInvalidEvent = errors.New("invalid notification event envelope or recipient")

// NotificationConsumer records a notification for every private order event.
type NotificationConsumer struct {
	consumer *broker.Consumer
	record   *recordnotification.Usecase
	queue    string
}

func NewNotificationConsumer(client *broker.Client, exchange, queue string, record *recordnotification.Usecase) *NotificationConsumer {
	conf := config.Consumer{Exchange: exchange, Queue: queue, RoutingKey: routingKey}
	return &NotificationConsumer{
		consumer: broker.NewConsumer(client, conf, broker.WithRetryHeader(retryHeader)),
		record:   record,
		queue:    queue,
	}
}

// Run consumes until ctx is cancelled.
func (c *NotificationConsumer) Run(ctx context.Context) {
	c.consumer.Run(ctx, c.handle)
}

func (c *NotificationConsumer) handle(ctx context.Context, d amqp.Delivery) error {
	cmd, err := decode(d, c.queue)
	if err != nil {
		return broker.Permanent(err)
	}
	err = c.record.Execute(ctx, cmd)
	if domainerrors.IsValidation(err) {
		return broker.Permanent(err)
	}
	return err
}

// decode checks that the envelope, the routing key and the payload agree on
// the event and its recipient.
func decode(d amqp.Delivery, queue string) (recordnotification.Command, error) {
	var event struct {
		ID         uuid.UUID       `json:"id"`
		Type       string          `json:"type"`
		Sequence   int64           `json:"sequence"`
		OccurredAt time.Time       `json:"occurred_at"`
		Payload    json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(d.Body, &event); err != nil {
		return recordnotification.Command{}, err
	}
	var payload struct {
		SchemaVersion int       `json:"schema_version"`
		EventType     string    `json:"event_type"`
		UserID        uuid.UUID `json:"user_id"`
		Order         struct {
			ID         uuid.UUID `json:"id"`
			SecurityID uuid.UUID `json:"security_id"`
		} `json:"order"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return recordnotification.Command{}, err
	}

	key := routingPrefix + payload.UserID.String() + "." + payload.EventType
	// A retried message comes straight from the queue instead of the exchange.
	retried := d.RoutingKey == queue && broker.RetryCount(d, retryHeader) > 0
	switch {
	case payload.SchemaVersion != schemaVersion,
		event.Sequence <= 0,
		payload.Order.ID == uuid.Nil,
		payload.Order.SecurityID == uuid.Nil,
		event.Type != key,
		d.RoutingKey != key && !retried,
		d.Type != "" && d.Type != key,
		d.MessageId != "" && d.MessageId != event.ID.String():
		return recordnotification.Command{}, errInvalidEvent
	}
	return recordnotification.Command{
		UserID:     payload.UserID,
		EventID:    event.ID,
		EventType:  payload.EventType,
		Payload:    event.Payload,
		OccurredAt: event.OccurredAt,
	}, nil
}
