package listnotifications

import (
	"context"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domainerrors"
)

const (
	defaultLimit = 50
	maxLimit     = 100
)

type Usecase struct {
	repo ports.NotificationRepository
}

func New(repo ports.NotificationRepository) *Usecase {
	return &Usecase{repo: repo}
}

func (u *Usecase) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.UserID == uuid.Nil {
		return Result{}, domainerrors.ErrInvalidUserID
	}
	limit := cmd.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	if limit < 1 || limit > maxLimit {
		return Result{}, domainerrors.ErrInvalidLimit
	}
	if cmd.After != nil && (cmd.After.ID == uuid.Nil || cmd.After.CreatedAt.IsZero()) {
		return Result{}, domainerrors.ErrInvalidCursor
	}

	// One extra row tells whether there is another page.
	notifications, err := u.repo.List(ctx, ports.ListFilter{
		UserID:     cmd.UserID,
		UnreadOnly: cmd.UnreadOnly,
		After:      cmd.After,
		Limit:      limit + 1,
	})
	if err != nil {
		return Result{}, err
	}
	result := Result{}
	if len(notifications) > limit {
		notifications = notifications[:limit]
		last := notifications[limit-1]
		result.Next = &ports.Cursor{ID: last.ID(), CreatedAt: last.CreatedAt()}
	}
	result.Notifications = make([]Notification, 0, len(notifications))
	for _, n := range notifications {
		result.Notifications = append(result.Notifications, Notification{
			ID:        n.ID(),
			EventType: n.EventType().String(),
			Payload:   n.Payload(),
			CreatedAt: n.CreatedAt(),
			ReadAt:    n.ReadAt(),
		})
	}
	return result, nil
}
