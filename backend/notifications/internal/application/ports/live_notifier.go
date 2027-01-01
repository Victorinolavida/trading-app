package ports

import (
	"context"

	"github.com/victorinolavida/notifications/internal/domain"
)

// LiveNotifier signals a new notification to the connected clients of its user.
type LiveNotifier interface {
	NotifyCreated(context.Context, *domain.Notification) error
}
