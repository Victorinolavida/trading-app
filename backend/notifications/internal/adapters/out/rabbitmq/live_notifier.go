package rabbitmq

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domain"
	broker "github.com/victorinolavida/pkg/broker/rabbitmq"
)

// liveExchange is where the gateway subscribes on behalf of each connected
// client, with the user id as the routing key.
const liveExchange = "notifications.live"

type LiveNotifier struct {
	publisher *broker.RawPublisher
}

func NewLiveNotifier(client *broker.Client) *LiveNotifier {
	return &LiveNotifier{publisher: broker.NewRawPublisher(client, liveExchange)}
}

var _ ports.LiveNotifier = (*LiveNotifier)(nil)

func (l *LiveNotifier) NotifyCreated(ctx context.Context, n *domain.Notification) error {
	body, err := liveSignal(n)
	if err != nil {
		return err
	}
	return l.publisher.Publish(ctx, n.UserID().String(), amqp.Publishing{ContentType: "application/json", Body: body})
}

func (l *LiveNotifier) Close() error { return l.publisher.Close() }

// liveSignal builds the message pushed to connected clients. The reason is
// included so they can explain a discarded order without another request.
func liveSignal(n *domain.Notification) ([]byte, error) {
	var payload struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(n.Payload(), &payload); err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		ID        uuid.UUID `json:"id"`
		EventType string    `json:"event_type"`
		Reason    string    `json:"reason,omitempty"`
	}{n.ID(), n.EventType().String(), payload.Reason})
}
