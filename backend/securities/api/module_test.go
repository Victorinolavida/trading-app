package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/victorinolavida/pkg/apperror"
	getudiquote "github.com/victorinolavida/securities/internal/application/usecases/get_udi_quote"
	"github.com/victorinolavida/securities/internal/domain"
	"github.com/victorinolavida/securities/internal/domainerrors"
)

type fakeQuotes struct{ err error }

func (f fakeQuotes) GetByDate(_ context.Context, date time.Time) (*domain.UDIQuote, error) {
	if f.err != nil {
		return nil, f.err
	}
	return domain.NewUDIQuote(date, decimal.RequireFromString("8.123456"))
}

func TestUDIValue(t *testing.T) {
	date := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	value, err := (&Module{udiQuote: getudiquote.New(fakeQuotes{})}).UDIValue(t.Context(), date)
	if err != nil || value.String() != "8.123456" {
		t.Fatalf("got %s, %v", value, err)
	}
	for _, tc := range []struct {
		err  error
		kind apperror.Kind
	}{
		{domainerrors.ErrUDIQuoteNotFound, apperror.NotFound},
		{errors.New("down"), apperror.Internal},
	} {
		_, err := (&Module{udiQuote: getudiquote.New(fakeQuotes{tc.err})}).UDIValue(t.Context(), date)
		if err == nil || apperror.KindOf(err) != tc.kind {
			t.Errorf("%v: got %v", tc.err, err)
		}
	}
}
