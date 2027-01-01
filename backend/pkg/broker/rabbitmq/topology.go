package rabbitmq

import (
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/victorinolavida/pkg/config"
)

// deadLetterTTL is how long rejected messages are kept: seven days, in milliseconds.
const deadLetterTTL = int32(604800000)

// DeadLetterQueue returns the name of the queue that holds the messages
// rejected from queue.
func DeadLetterQueue(queue string) string { return queue + ".dlq" }

// DeclareExchange declares a durable topic exchange.
func DeclareExchange(ch *amqp.Channel, exchange string) error {
	return ch.ExchangeDeclare(
		exchange,
		"topic",
		true,  // durable
		false, // auto-delete
		false, // internal
		false, // no-wait
		nil,
	)
}

// DeclareWorkQueue declares a durable queue bound to a topic exchange, together
// with its dead letter queue.
//
// RabbitMQ refuses to redeclare a queue with different arguments, so every
// service that declares the same queue has to use the same ones.
func DeclareWorkQueue(ch *amqp.Channel, conf config.Consumer) error {
	if err := DeclareExchange(ch, conf.Exchange); err != nil {
		return err
	}
	dlq := DeadLetterQueue(conf.Queue)
	if _, err := ch.QueueDeclare(dlq, true, false, false, false, amqp.Table{"x-message-ttl": deadLetterTTL}); err != nil {
		return err
	}
	// Dead-lettering through the default exchange sends rejected messages to the DLQ.
	if _, err := ch.QueueDeclare(conf.Queue, true, false, false, false, amqp.Table{"x-dead-letter-exchange": "", "x-dead-letter-routing-key": dlq}); err != nil {
		return err
	}
	return ch.QueueBind(conf.Queue, conf.RoutingKey, conf.Exchange, false, nil)
}
