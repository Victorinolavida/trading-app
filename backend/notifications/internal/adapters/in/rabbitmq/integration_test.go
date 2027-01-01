package rabbitmq

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	live "github.com/victorinolavida/notifications/internal/adapters/out/rabbitmq"
	recordnotification "github.com/victorinolavida/notifications/internal/application/usecases/record_notification"
	"github.com/victorinolavida/notifications/internal/domain"
	broker "github.com/victorinolavida/pkg/broker/rabbitmq"
)

// Retries and dead-lettering after temporary failures are covered in pkg. This
// checks the wiring: order event in, live signal out, invalid event to the DLQ.
func TestConsumerIntegrationSignalsAndDeadLetters(t *testing.T) {
	if os.Getenv("NOTIFICATION_INTEGRATION") != "1" {
		t.Skip("set NOTIFICATION_INTEGRATION=1 to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := broker.NewClient("amqp://guest:guest@localhost:5672/")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ch, err := client.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer ch.Close()
	name := "notification.consumer." + strings.ReplaceAll(uuid.NewString(), "-", "")
	defer func() {
		_, _ = ch.QueueDelete(name, false, false, false)
		_, _ = ch.QueueDelete(name+".dlq", false, false, false)
		_ = ch.ExchangeDelete(name, false, false)
	}()

	user, id := uuid.New(), uuid.New()
	if err := broker.DeclareExchange(ch, "notifications.live"); err != nil {
		t.Fatal(err)
	}
	signals, err := ch.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.QueueBind(signals.Name, user.String(), "notifications.live", false, nil); err != nil {
		t.Fatal(err)
	}

	repo := &fakeRepo{saved: map[uuid.UUID]*domain.Notification{}}
	c := NewNotificationConsumer(client, name, name, recordnotification.New(repo, live.NewLiveNotifier(client)))
	done := make(chan struct{})
	go func() { defer close(done); c.Run(ctx) }()

	get := func(queue string) amqp.Delivery {
		t.Helper()
		for {
			// A missing queue closes the channel, so each try uses its own.
			probe, err := client.Channel()
			if err != nil {
				t.Fatal(err)
			}
			d, ok, err := probe.Get(queue, true)
			_ = probe.Close()
			if err == nil && ok {
				return d
			}
			select {
			case <-ctx.Done():
				t.Fatalf("no message in %s: %v", queue, err)
			case <-time.After(30 * time.Millisecond):
			}
		}
	}
	waitForQueue(ctx, t, client, name)
	event := orderEvent(t, user, id, "order.created")
	for _, body := range [][]byte{event.Body, []byte(`{}`)} {
		if err := ch.PublishWithContext(ctx, name, event.RoutingKey, false, false, amqp.Publishing{Body: body, DeliveryMode: amqp.Persistent}); err != nil {
			t.Fatal(err)
		}
	}

	// The queue is exclusive to this connection, which the probe channels share.
	var signal struct {
		ID        uuid.UUID `json:"id"`
		EventType string    `json:"event_type"`
	}
	message := get(signals.Name)
	if err := json.Unmarshal(message.Body, &signal); err != nil || signal.EventType != "order.created" {
		t.Fatalf("invalid signal: %s (%v)", message.Body, err)
	}
	if d := get(name + ".dlq"); string(d.Body) != `{}` {
		t.Fatalf("wrong dead letter: %s", d.Body)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("consumer did not stop")
	}
	if saved := repo.saved[id]; saved == nil || saved.ID() != signal.ID {
		t.Fatalf("signal %s does not match the saved notification", signal.ID)
	}
}

// waitForQueue waits until the consumer has declared and bound its queue.
func waitForQueue(ctx context.Context, t *testing.T, client *broker.Client, queue string) {
	t.Helper()
	for {
		ch, err := client.Channel()
		if err != nil {
			t.Fatal(err)
		}
		q, err := ch.QueueDeclarePassive(queue, true, false, false, false, nil)
		_ = ch.Close()
		if err == nil && q.Consumers > 0 {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("consumer did not start: %v", err)
		case <-time.After(30 * time.Millisecond):
		}
	}
}
