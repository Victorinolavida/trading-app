package ports

import (
	"context"
	"time"

	"github.com/victorinolavida/securities/internal/domain"
)

type UDIQuoteRepository interface {
	// GetByDate returns domainerrors.ErrUDIQuoteNotFound when that date has no quote.
	GetByDate(ctx context.Context, date time.Time) (*domain.UDIQuote, error)
}
