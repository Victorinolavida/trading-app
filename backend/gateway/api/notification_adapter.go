package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	notificationsapi "github.com/victorinolavida/notifications/api"
	"github.com/victorinolavida/pkg/apperror"
)

// notificationAdapter implements the gateway notifications port with the
// notifications module.
type notificationAdapter struct{ notifications *notificationsapi.Module }

var _ ports.NotificationService = notificationAdapter{}

func (a notificationAdapter) List(ctx context.Context, req dtos.ListNotificationsRequest) (dtos.ListNotificationsResponse, error) {
	cursor, err := decodeCursor(req.Cursor)
	if err != nil {
		return dtos.ListNotificationsResponse{}, err
	}
	page, err := a.notifications.List(ctx, notificationsapi.ListQuery{
		UserID:     req.UserID,
		UnreadOnly: req.UnreadOnly,
		Limit:      int(req.Limit),
		Cursor:     cursor,
	})
	if err != nil {
		return dtos.ListNotificationsResponse{}, err
	}
	res := dtos.ListNotificationsResponse{Notifications: make([]dtos.Notification, 0, len(page.Notifications))}
	for _, n := range page.Notifications {
		res.Notifications = append(res.Notifications, dtos.Notification(n))
	}
	if res.NextCursor, err = encodeCursor(page.Next); err != nil {
		return dtos.ListNotificationsResponse{}, err
	}
	return res, nil
}

func (a notificationAdapter) CountUnread(ctx context.Context, userID string) (int64, error) {
	return a.notifications.UnreadCount(ctx, userID)
}

func (a notificationAdapter) MarkRead(ctx context.Context, userID, notificationID string) error {
	return a.notifications.MarkRead(ctx, userID, notificationID)
}

func (a notificationAdapter) MarkAllRead(ctx context.Context, userID string) error {
	return a.notifications.MarkAllRead(ctx, userID)
}

func (notificationAdapter) Close() error { return nil }

// cursorJSON is the cursor inside the opaque value that API clients receive. It
// has the format of the separate services: JSON in base64.
type cursorJSON struct {
	CreatedAt time.Time `json:"createdAt"`
	ID        string    `json:"id"`
}

func decodeCursor(value string) (*notificationsapi.Cursor, error) {
	if value == "" {
		return nil, nil
	}
	var cursor cursorJSON
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err == nil {
		err = json.Unmarshal(raw, &cursor)
	}
	if err != nil {
		return nil, apperror.Wrap(apperror.InvalidArgument, "invalid cursor", err)
	}
	return &notificationsapi.Cursor{ID: cursor.ID, CreatedAt: cursor.CreatedAt}, nil
}

func encodeCursor(cursor *notificationsapi.Cursor) (*string, error) {
	if cursor == nil {
		return nil, nil
	}
	raw, err := json.Marshal(cursorJSON{ID: cursor.ID, CreatedAt: cursor.CreatedAt})
	if err != nil {
		return nil, fmt.Errorf("encode cursor: %w", err)
	}
	value := base64.RawURLEncoding.EncodeToString(raw)
	return &value, nil
}
