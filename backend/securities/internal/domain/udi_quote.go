package domain

import (
	"time"

	"github.com/shopspring/decimal"
	"github.com/victorinolavida/securities/internal/domainerrors"
)

// UDIQuote is the value of one UDI in MXN on a calendar date.
type UDIQuote struct {
	date  time.Time
	value decimal.Decimal
}

func (q UDIQuote) Date() time.Time        { return q.date }
func (q UDIQuote) Value() decimal.Decimal { return q.value }

func NewUDIQuote(date time.Time, value decimal.Decimal) (*UDIQuote, error) {
	if date.IsZero() {
		return nil, domainerrors.ErrInvalidQuoteDate
	}
	if !value.IsPositive() {
		return nil, domainerrors.ErrInvalidUDIValue
	}
	return &UDIQuote{date: date, value: value}, nil
}
