package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/domainerrors"
)

// Notification tells one user about one event.
type Notification struct {
	id        uuid.UUID
	userID    uuid.UUID
	eventID   uuid.UUID
	eventType EventType
	payload   json.RawMessage
	createdAt time.Time
	readAt    *time.Time
}

func (n Notification) ID() uuid.UUID            { return n.id }
func (n Notification) UserID() uuid.UUID        { return n.userID }
func (n Notification) EventID() uuid.UUID       { return n.eventID }
func (n Notification) EventType() EventType     { return n.eventType }
func (n Notification) Payload() json.RawMessage { return n.payload }
func (n Notification) CreatedAt() time.Time     { return n.createdAt }
func (n Notification) ReadAt() *time.Time       { return n.readAt }

// NewNotification creates an unread notification dated when the event occurred.
func NewNotification(userID, eventID uuid.UUID, eventType string, payload json.RawMessage, occurredAt time.Time) (*Notification, error) {
	if userID == uuid.Nil {
		return nil, domainerrors.ErrInvalidUserID
	}
	if eventID == uuid.Nil {
		return nil, domainerrors.ErrInvalidEventID
	}
	kind, err := NewEventType(eventType)
	if err != nil {
		return nil, err
	}
	if !json.Valid(payload) {
		return nil, domainerrors.ErrInvalidPayload
	}
	if occurredAt.IsZero() {
		return nil, domainerrors.ErrInvalidEventTime
	}
	return &Notification{
		id:        uuid.New(),
		userID:    userID,
		eventID:   eventID,
		eventType: kind,
		payload:   payload,
		createdAt: occurredAt,
	}, nil
}

// ReconstructNotification rebuilds a stored notification.
func ReconstructNotification(id, userID, eventID uuid.UUID, eventType string, payload json.RawMessage, createdAt time.Time, readAt *time.Time) *Notification {
	return &Notification{
		id:        id,
		userID:    userID,
		eventID:   eventID,
		eventType: EventType(eventType),
		payload:   payload,
		createdAt: createdAt,
		readAt:    readAt,
	}
}
