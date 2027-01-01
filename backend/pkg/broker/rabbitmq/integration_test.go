package rabbitmq

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/victorinolavida/pkg/config"
)

const testRetryHeader = "test-retries"

func connect(t *testing.T) (*Client, *amqp.Channel, string) {
	t.Helper()
	if os.Getenv("NOTIFICATION_INTEGRATION") != "1" {
		t.Skip("set NOTIFICATION_INTEGRATION=1 to run")
	}
	client, err := NewClient("amqp://guest:guest@localhost:5672/")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	ch, err := client.Channel()
	if err != nil {
		t.Fatal(err)
	}
	return client, ch, "pkg.test." + strings.ReplaceAll(uuid.NewString(), "-", "")
}

// next waits for a message in the queue.
func next(ctx context.Context, t *testing.T, ch *amqp.Channel, queue string) amqp.Delivery {
	t.Helper()
	for {
		d, ok, err := ch.Get(queue, true)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			return d
		}
		select {
		case <-ctx.Done():
			t.Fatalf("no message in %s", queue)
		case <-time.After(30 * time.Millisecond):
		}
	}
}

func TestConsumerIntegrationRetryAndDeadLetter(t *testing.T) {
	client, ch, name := connect(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conf := config.Consumer{Exchange: name, Queue: name, RoutingKey: "orders.*"}
	t.Cleanup(func() {
		_, _ = ch.QueueDelete(name, false, false, false)
		_, _ = ch.QueueDelete(DeadLetterQueue(name), false, false, false)
		_ = ch.ExchangeDelete(name, false, false)
	})
	// Declared here too: a second declaration must not conflict with the consumer's.
	if err := DeclareWorkQueue(ch, conf); err != nil {
		t.Fatal(err)
	}

	var failures atomic.Int32
	failures.Store(2)
	handled := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- NewConsumer(client, conf, WithRetryHeader(testRetryHeader)).consume(ctx, func(_ context.Context, d amqp.Delivery) error {
			if string(d.Body) == "invalid" {
				return Permanent(errors.New("invalid"))
			}
			if failures.Add(-1) >= 0 {
				return errors.New("temporary failure")
			}
			handled <- d.MessageId
			return nil
		})
	}()
	publish := func(body, id string) {
		t.Helper()
		if err := ch.PublishWithContext(ctx, name, "orders.created", false, false, amqp.Publishing{Body: []byte(body), MessageId: id, DeliveryMode: amqp.Persistent}); err != nil {
			t.Fatal(err)
		}
	}

	publish("valid", "retried")
	select {
	case id := <-handled:
		if id != "retried" {
			t.Fatalf("wrong message %q", id)
		}
	case <-ctx.Done():
		t.Fatal("retry did not succeed")
	}

	publish("invalid", "rejected")
	if d := next(ctx, t, ch, DeadLetterQueue(name)); d.MessageId != "rejected" || RetryCount(d, testRetryHeader) != 0 {
		t.Fatalf("permanent failure was retried or lost: %q %v", d.MessageId, d.Headers)
	}

	failures.Store(100)
	publish("valid", "exhausted")
	if d := next(ctx, t, ch, DeadLetterQueue(name)); d.MessageId != "exhausted" || RetryCount(d, testRetryHeader) != maxRetries {
		t.Fatalf("wrong dead letter: %q %v", d.MessageId, d.Headers)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("consumer did not stop")
	}
}

func TestRawPublisherIntegrationReopensChannel(t *testing.T) {
	client, ch, name := connect(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	publisher := NewRawPublisher(client, name)
	t.Cleanup(func() { _ = ch.ExchangeDelete(name, false, false) })
	if err := DeclareExchange(ch, name); err != nil {
		t.Fatal(err)
	}
	queue, err := ch.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.QueueBind(queue.Name, "key", name, false, nil); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"first", "after the channel closed"} {
		if err := publisher.Publish(ctx, "key", amqp.Publishing{Body: []byte(body)}); err != nil {
			t.Fatal(err)
		}
		if d := next(ctx, t, ch, queue.Name); string(d.Body) != body {
			t.Fatalf("got %q, want %q", d.Body, body)
		}
		// What a lost connection leaves behind: a closed channel.
		if err := publisher.ch.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := publisher.Close(); err != nil {
		t.Fatal(err)
	}
}
