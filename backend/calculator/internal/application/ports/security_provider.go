package ports

import (
	"context"

	"github.com/google/uuid"
	"github.com/victorinolavida/calculator/internal/domain"
)

type SecurityProvider interface {
	// GetBond returns domainerrors.ErrSecurityNotFound for an unknown id.
	GetBond(ctx context.Context, publicID uuid.UUID) (*domain.Bond, error)
}
