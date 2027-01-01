package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/victorinolavida/pkg/apperror"
)

const settlement = "2027-01-04T00:00:00Z"

type fakeSecurities struct {
	security Security
	err      error
	udi      decimal.Decimal
	udiErr   error
}

func (f fakeSecurities) GetSecurity(context.Context, uuid.UUID) (Security, error) {
	return f.security, f.err
}

func (f fakeSecurities) GetUDIValue(context.Context, time.Time) (decimal.Decimal, error) {
	return f.udi, f.udiErr
}

func bond(currency string) Security {
	return Security{Name: "BOND 8 01/04/30", Type: "M", Currency: currency, MaturityDate: time.Date(2030, 1, 4, 0, 0, 0, 0, time.UTC), NominalValue: "100"}
}

func TestPriceConvertsUDIBonds(t *testing.T) {
	missing := apperror.New(apperror.NotFound, "UDI quote not found")
	for _, tc := range []struct {
		name       string
		securities fakeSecurities
		factor     string // MXN value divided by the clean price, empty without a value
	}{
		{"peso bond needs no quote", fakeSecurities{security: bond("MXN"), udiErr: errors.New("not used")}, "1"},
		{"UDI bond with a quote", fakeSecurities{security: bond("UDI"), udi: decimal.NewFromInt(8)}, "8"},
		{"UDI bond without a quote", fakeSecurities{security: bond("UDI"), udiErr: missing}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := New(tc.securities).Price(t.Context(), PriceRequest{SecurityID: uuid.NewString(), SettlementDate: settlement, Yield: "0.08"})
			require.NoError(t, err)
			require.True(t, decimal.RequireFromString(got.CleanPrice).IsPositive())
			if tc.factor == "" {
				require.Empty(t, got.MXNValue)
				return
			}
			ratio := decimal.RequireFromString(got.MXNValue).Div(decimal.RequireFromString(got.CleanPrice))
			require.Equal(t, tc.factor, ratio.Round(4).String())
		})
	}
}

func TestErrorKinds(t *testing.T) {
	id := uuid.NewString()
	found := fakeSecurities{security: bond("MXN")}
	badNominal := bond("MXN")
	badNominal.NominalValue = "nope"
	for _, tc := range []struct {
		name          string
		securities    fakeSecurities
		id, date      string
		value         string
		kind          apperror.Kind
		message       string
		skipCashflows bool
	}{
		{"unknown security", fakeSecurities{err: apperror.New(apperror.NotFound, "x")}, id, settlement, "1", apperror.InvalidArgument, "security not found", false},
		{"invalid security id", found, "bad", settlement, "1", apperror.InvalidArgument, "invalid security_id", false},
		{"invalid date", found, id, "2027-01-04", "1", apperror.InvalidArgument, "invalid settlement_date", false},
		{"after maturity", found, id, "2031-01-04T00:00:00Z", "1", apperror.InvalidArgument, "settlement date is after maturity", false},
		{"securities failure", fakeSecurities{err: errors.New("down")}, id, settlement, "1", apperror.Internal, "calculation failed", false},
		{"bad reference data", fakeSecurities{security: badNominal}, id, settlement, "1", apperror.Internal, "calculation failed", false},
		{"invalid number", found, id, settlement, "nope", apperror.InvalidArgument, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := New(tc.securities)
			_, priceErr := m.Price(t.Context(), PriceRequest{SecurityID: tc.id, SettlementDate: tc.date, Yield: tc.value})
			_, yieldErr := m.Yield(t.Context(), YieldRequest{SecurityID: tc.id, SettlementDate: tc.date, CleanPrice: tc.value})
			errs := []error{priceErr, yieldErr}
			if !tc.skipCashflows {
				_, cashflowsErr := m.Cashflows(t.Context(), CashflowsRequest{SecurityID: tc.id, SettlementDate: tc.date})
				errs = append(errs, cashflowsErr)
			}
			for _, err := range errs {
				appErr, ok := apperror.As(err)
				require.True(t, ok, "unclassified error: %v", err)
				require.Equal(t, tc.kind, appErr.Kind)
				if tc.message != "" {
					require.Equal(t, tc.message, appErr.Message)
				}
			}
		})
	}
}

func TestCashflowsDefaultsToToday(t *testing.T) {
	security := bond("MXN")
	security.MaturityDate = time.Now().UTC().AddDate(2, 0, 0)
	flows, err := New(fakeSecurities{security: security}).Cashflows(t.Context(), CashflowsRequest{SecurityID: uuid.NewString()})
	require.NoError(t, err)
	require.NotEmpty(t, flows)
}
