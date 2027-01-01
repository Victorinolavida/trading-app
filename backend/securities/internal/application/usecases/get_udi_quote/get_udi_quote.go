package getudiquote

import (
	"context"
	"time"

	"github.com/victorinolavida/securities/internal/application/ports"
	"github.com/victorinolavida/securities/internal/domainerrors"
)

type Usecase struct {
	repo ports.UDIQuoteRepository
}

func New(repo ports.UDIQuoteRepository) *Usecase {
	return &Usecase{repo}
}

// Execute returns the quote of exactly that date. It never falls back to an
// earlier one.
func (u *Usecase) Execute(ctx context.Context, date time.Time) (Result, error) {
	if date.IsZero() {
		return Result{}, domainerrors.ErrInvalidQuoteDate
	}
	quote, err := u.repo.GetByDate(ctx, date)
	if err != nil {
		return Result{}, err
	}
	return Result{Date: quote.Date().Format(time.DateOnly), Value: quote.Value().String()}, nil
}
