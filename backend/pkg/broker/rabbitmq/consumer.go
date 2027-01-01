package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/victorinolavida/pkg/config"
)

const (
	maxRetries         int32 = 3
	consumerRetryDelay       = 2 * time.Second
	defaultRetryHeader       = "x-retries"
)

// HandlerFunc processes a single delivery. The consumer settles the message:
//
//   - nil acknowledges it
//   - an error wrapped with Permanent sends it to the dead letter queue
//   - any other error retries it, then sends it to the dead letter queue
//
// Deliveries can repeat, so handlers have to be idempotent.
type HandlerFunc func(ctx context.Context, d amqp.Delivery) error

type permanentError struct{ err error }

func (e permanentError) Error() string { return e.err.Error() }
func (e permanentError) Unwrap() error { return e.err }

// Permanent marks an error that retrying cannot fix, e.g. a malformed message.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanentError{err}
}

// Consumer reads messages one at a time from a work queue.
type Consumer struct {
	client      *Client
	conf        config.Consumer
	retryHeader string
}

type ConsumerOption func(*Consumer)

// WithRetryHeader changes the message header that counts the retries.
func WithRetryHeader(name string) ConsumerOption {
	return func(c *Consumer) { c.retryHeader = name }
}

func NewConsumer(client *Client, conf config.Consumer, opts ...ConsumerOption) *Consumer {
	c := &Consumer{client: client, conf: conf, retryHeader: defaultRetryHeader}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Run consumes until ctx is cancelled. It opens a new channel after a
// connection loss; unacknowledged deliveries return to the queue.
func (c *Consumer) Run(ctx context.Context, handler HandlerFunc) {
	for ctx.Err() == nil {
		if err := c.consume(ctx, handler); err != nil && ctx.Err() == nil {
			slog.Error("rabbitmq: consumer stopped", slog.String("queue", c.conf.Queue), slog.Any("error", err))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(consumerRetryDelay):
		}
	}
}

func (c *Consumer) consume(ctx context.Context, handler HandlerFunc) error {
	ch, err := c.client.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	if err := DeclareWorkQueue(ch, c.conf); err != nil {
		return err
	}
	if err := ch.Qos(1, 0, false); err != nil {
		return err
	}
	if err := ch.Confirm(false); err != nil {
		return err
	}
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	deliveries, err := ch.Consume(
		c.conf.Queue,
		"",    // consumer tag
		false, // auto-ack
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,
	)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-deliveries:
			if !ok {
				return errors.New("delivery channel closed")
			}
			if err := c.settle(ctx, ch, returns, d, handler(ctx, d)); err != nil {
				return err
			}
		}
	}
}

// settle acknowledges, retries or rejects a delivery. An error means that the
// channel can no longer be used.
func (c *Consumer) settle(ctx context.Context, ch *amqp.Channel, returns <-chan amqp.Return, d amqp.Delivery, handlerErr error) error {
	if handlerErr == nil {
		return d.Ack(false)
	}
	var permanent permanentError
	if errors.As(handlerErr, &permanent) {
		slog.Warn("rabbitmq: message rejected", slog.String("queue", c.conf.Queue), slog.Any("error", handlerErr))
		return d.Reject(false)
	}
	// On shutdown the message goes back to the queue without using up a retry.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slog.Error("rabbitmq: handler failed", slog.String("queue", c.conf.Queue), slog.Any("error", handlerErr))
	retries := RetryCount(d, c.retryHeader)
	if retries >= maxRetries {
		return d.Reject(false)
	}
	if err := c.republish(ctx, ch, returns, d, retries+1); err != nil {
		return err
	}
	return d.Ack(false)
}

// republish puts a copy of the delivery back at the end of the queue.
func (c *Consumer) republish(ctx context.Context, ch *amqp.Channel, returns <-chan amqp.Return, d amqp.Delivery, retries int32) error {
	headers := amqp.Table{}
	for k, v := range d.Headers {
		headers[k] = v
	}
	headers[c.retryHeader] = retries
	conf, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", c.conf.Queue, true, false, amqp.Publishing{
		Headers:      headers,
		ContentType:  d.ContentType,
		DeliveryMode: amqp.Persistent,
		MessageId:    d.MessageId,
		Type:         d.Type,
		Timestamp:    d.Timestamp,
		Body:         d.Body,
	})
	if err != nil {
		return err
	}
	acked, err := conf.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !acked {
		return ErrNotConfirmed
	}
	select {
	case returned := <-returns:
		return fmt.Errorf("rabbitmq: retry unroutable: %s", returned.ReplyText)
	default:
		return nil
	}
}

// RetryCount returns how many times the delivery was retried, according to the
// given header.
func RetryCount(d amqp.Delivery, header string) int32 {
	if n, ok := d.Headers[header].(int32); ok && n >= 0 {
		return n
	}
	return 0
}
