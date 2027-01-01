package ports

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

type UDIProvider interface {
	// GetUDIValue returns the MXN value of one UDI on a calendar date, or
	// domainerrors.ErrUDIQuoteNotFound when that date has no quote.
	GetUDIValue(ctx context.Context, date time.Time) (decimal.Decimal, error)
}
