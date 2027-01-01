package rabbitmq

import (
	"context"
	"fmt"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

// RawPublisher sends messages that do not use the broker.Event envelope to a
// topic exchange. It opens a new channel when the previous one was closed, so
// it keeps working after a reconnect.
type RawPublisher struct {
	client   *Client
	exchange string

	m  sync.Mutex
	ch *amqp.Channel
}

func NewRawPublisher(client *Client, exchange string) *RawPublisher {
	return &RawPublisher{client: client, exchange: exchange}
}

func (p *RawPublisher) channel() (*amqp.Channel, error) {
	p.m.Lock()
	defer p.m.Unlock()
	if p.ch != nil && !p.ch.IsClosed() {
		return p.ch, nil
	}
	ch, err := p.client.Channel()
	if err != nil {
		return nil, err
	}
	if err := DeclareExchange(ch, p.exchange); err != nil {
		_ = ch.Close()
		return nil, err
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return nil, err
	}
	p.ch = ch
	return ch, nil
}

// Publish sends a message and waits for the broker to confirm it.
func (p *RawPublisher) Publish(ctx context.Context, routingKey string, msg amqp.Publishing) error {
	ch, err := p.channel()
	if err != nil {
		return err
	}
	conf, err := ch.PublishWithDeferredConfirmWithContext(ctx, p.exchange, routingKey, false, false, msg)
	if err != nil {
		return fmt.Errorf("rabbitmq: publish to %s: %w", p.exchange, err)
	}
	acked, err := conf.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("rabbitmq: wait confirm from %s: %w", p.exchange, err)
	}
	if !acked {
		return ErrNotConfirmed
	}
	return nil
}

func (p *RawPublisher) Close() error {
	p.m.Lock()
	defer p.m.Unlock()
	if p.ch == nil || p.ch.IsClosed() {
		return nil
	}
	return p.ch.Close()
}
