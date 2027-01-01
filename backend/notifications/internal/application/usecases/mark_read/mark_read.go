package markread

import (
	"context"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domainerrors"
)

type Usecase struct {
	repo ports.NotificationRepository
}

func New(repo ports.NotificationRepository) *Usecase {
	return &Usecase{repo: repo}
}

// Execute marks a notification as read. One that belongs to another user is
// reported as not found.
func (u *Usecase) Execute(ctx context.Context, cmd Command) error {
	if cmd.UserID == uuid.Nil {
		return domainerrors.ErrInvalidUserID
	}
	if cmd.NotificationID == uuid.Nil {
		return domainerrors.ErrInvalidNotificationID
	}
	found, err := u.repo.MarkRead(ctx, cmd.UserID, cmd.NotificationID)
	if err != nil {
		return err
	}
	if !found {
		return domainerrors.ErrNotificationNotFound
	}
	return nil
}
