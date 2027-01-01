package recordnotification

import (
	"context"
	"log/slog"

	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domain"
)

type Usecase struct {
	repo ports.NotificationRepository
	live ports.LiveNotifier
}

func New(repo ports.NotificationRepository, live ports.LiveNotifier) *Usecase {
	return &Usecase{repo: repo, live: live}
}

// Execute stores the notification and signals it to the user. Repeating the
// same event neither stores nor signals it again.
func (u *Usecase) Execute(ctx context.Context, cmd Command) error {
	notification, err := domain.NewNotification(cmd.UserID, cmd.EventID, cmd.EventType, cmd.Payload, cmd.OccurredAt)
	if err != nil {
		return err
	}
	created, err := u.repo.Save(ctx, notification)
	if err != nil || !created {
		return err
	}
	// The signal is best effort: clients reload their notifications on reconnect.
	if err := u.live.NotifyCreated(ctx, notification); err != nil {
		slog.Warn("notification live signal failed", slog.Any("error", err))
	}
	return nil
}
