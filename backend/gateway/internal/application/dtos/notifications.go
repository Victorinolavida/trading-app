package dtos

import (
	"encoding/json"
	"time"
)

type ListNotificationsRequest struct {
	UserID     string
	UnreadOnly bool
	// Limit is the page size. Zero means the default of the service.
	Limit int32
	// Cursor is the NextCursor of the previous page.
	Cursor string
}

type Notification struct {
	ID        string          `json:"id"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
	ReadAt    *time.Time      `json:"read_at"`
}

type ListNotificationsResponse struct {
	Notifications []Notification `json:"notifications"`
	// NextCursor is nil on the last page.
	NextCursor *string `json:"next_cursor"`
}
