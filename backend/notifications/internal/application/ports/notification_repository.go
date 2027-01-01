package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/domain"
)

// Cursor is the position of the last notification of a page.
type Cursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type ListFilter struct {
	UserID     uuid.UUID
	UnreadOnly bool
	After      *Cursor
	Limit      int
}

// NotificationRepository only returns or changes the notifications of the given user.
type NotificationRepository interface {
	// Save stores an event once per user. It reports whether the notification is new.
	Save(context.Context, *domain.Notification) (bool, error)
	// List returns the newest notifications first.
	List(context.Context, ListFilter) ([]*domain.Notification, error)
	CountUnread(ctx context.Context, userID uuid.UUID) (int64, error)
	// MarkRead reports whether the user has that notification.
	MarkRead(ctx context.Context, userID, id uuid.UUID) (bool, error)
	// MarkAllRead returns how many notifications were unread.
	MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error)
}
