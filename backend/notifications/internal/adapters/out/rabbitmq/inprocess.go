package rabbitmq

import (
	"context"

	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domain"
)

// LiveTopic is where a user's live signals are published in process.
func LiveTopic(userID string) string { return liveExchange + "." + userID }

// Signaler publishes to the subscribers of the same process.
type Signaler interface {
	Publish(topic string, body []byte)
}

// InProcessLiveNotifier is the counterpart of LiveNotifier for clients connected
// to this process. It lives beside it to send the same message.
type InProcessLiveNotifier struct {
	live Signaler
}

func NewInProcessLiveNotifier(live Signaler) *InProcessLiveNotifier {
	return &InProcessLiveNotifier{live: live}
}

var _ ports.LiveNotifier = (*InProcessLiveNotifier)(nil)

func (l *InProcessLiveNotifier) NotifyCreated(_ context.Context, n *domain.Notification) error {
	body, err := liveSignal(n)
	if err != nil {
		return err
	}
	l.live.Publish(LiveTopic(n.UserID().String()), body)
	return nil
}
