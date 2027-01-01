package domain

import (
	"fmt"

	"github.com/victorinolavida/notifications/internal/domainerrors"
)

// EventType is the event that a user is notified about.
type EventType string

const (
	OrderCreated   EventType = "order.created"
	OrderCanceled  EventType = "order.canceled"
	OrderExpired   EventType = "order.expired"
	OrderExecuted  EventType = "order.executed"
	OrderDiscarded EventType = "order.discarded"
)

func NewEventType(val string) (EventType, error) {
	switch t := EventType(val); t {
	case OrderCreated, OrderCanceled, OrderExpired, OrderExecuted, OrderDiscarded:
		return t, nil
	default:
		return "", fmt.Errorf("%w: %q", domainerrors.ErrInvalidEventType, val)
	}
}

func (t EventType) String() string { return string(t) }
