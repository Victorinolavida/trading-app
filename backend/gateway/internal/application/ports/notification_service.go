package ports

import (
	"context"

	"github.com/victorinolavida/gateway/internal/application/dtos"
)

type NotificationService interface {
	List(ctx context.Context, req dtos.ListNotificationsRequest) (dtos.ListNotificationsResponse, error)
	CountUnread(ctx context.Context, userID string) (int64, error)
	MarkRead(ctx context.Context, userID, notificationID string) error
	MarkAllRead(ctx context.Context, userID string) error
	Close() error
}
