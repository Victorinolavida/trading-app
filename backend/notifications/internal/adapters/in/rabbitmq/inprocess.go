package rabbitmq

import (
	"context"

	amqp "github.com/rabbitmq/amqp091-go"
	recordnotification "github.com/victorinolavida/notifications/internal/application/usecases/record_notification"
	"github.com/victorinolavida/notifications/internal/domainerrors"
	"github.com/victorinolavida/pkg/apperror"
)

// InProcessReceiver records the events handed over by a module of the same
// process. It is the counterpart of NotificationConsumer, and lives beside it to
// apply the same validation.
type InProcessReceiver struct {
	record *recordnotification.Usecase
}

func NewInProcessReceiver(record *recordnotification.Usecase) *InProcessReceiver {
	return &InProcessReceiver{record: record}
}

// Receive returns once the notification is saved. Receiving an event again does
// nothing. An InvalidArgument error means that retrying cannot succeed.
func (r *InProcessReceiver) Receive(ctx context.Context, routingKey string, event []byte) error {
	cmd, err := decode(amqp.Delivery{RoutingKey: routingKey, Body: event}, "")
	if err != nil {
		return apperror.Wrap(apperror.InvalidArgument, "invalid notification event", err)
	}
	err = r.record.Execute(ctx, cmd)
	if domainerrors.IsValidation(err) {
		return apperror.Wrap(apperror.InvalidArgument, "invalid notification event", err)
	}
	return err
}
