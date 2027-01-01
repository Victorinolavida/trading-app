package countunread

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

func (u *Usecase) Execute(ctx context.Context, userID uuid.UUID) (int64, error) {
	if userID == uuid.Nil {
		return 0, domainerrors.ErrInvalidUserID
	}
	return u.repo.CountUnread(ctx, userID)
}
