package listnotifications

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/application/ports"
)

type Command struct {
	UserID     uuid.UUID
	UnreadOnly bool
	After      *ports.Cursor
	// Limit is the page size. Zero means the default.
	Limit int
}

type Notification struct {
	ID        uuid.UUID
	EventType string
	Payload   json.RawMessage
	CreatedAt time.Time
	ReadAt    *time.Time
}

type Result struct {
	Notifications []Notification
	// Next is nil on the last page.
	Next *ports.Cursor
}
