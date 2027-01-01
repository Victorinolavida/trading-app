package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/victorinolavida/securities/internal/domainerrors"
)

func TestNewUDIQuote(t *testing.T) {
	date := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		date  time.Time
		value string
		want  error
	}{
		{"valid", date, "8.123456", nil},
		{"zero value", date, "0", domainerrors.ErrInvalidUDIValue},
		{"negative value", date, "-1", domainerrors.ErrInvalidUDIValue},
		{"no date", time.Time{}, "8", domainerrors.ErrInvalidQuoteDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewUDIQuote(tc.date, decimal.RequireFromString(tc.value)); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
