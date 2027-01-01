package calculateprice

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/calculator/internal/domain"
	"github.com/victorinolavida/calculator/internal/domainerrors"
)

type bondStub struct {
	bond *domain.Bond
	err  error
}

func (s bondStub) GetBond(context.Context, uuid.UUID) (*domain.Bond, error) { return s.bond, s.err }

type udiStub func(time.Time) (decimal.Decimal, error)

func (lookup udiStub) GetUDIValue(_ context.Context, date time.Time) (decimal.Decimal, error) {
	return lookup(date)
}

var (
	settlement = time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	yield      = decimal.RequireFromString("0.04")
)

func bond(name, securityType, currency string) bondStub {
	return bondStub{bond: domain.NewBond(uuid.New(), name, securityType, currency, settlement.AddDate(0, 0, 91), domain.Decimal(100*domain.DecimalScale))}
}

func TestPriceConvertsUDIBondsBySettlementDate(t *testing.T) {
	// 22:00 in Mexico is already the next day in UTC. The quote is the one of
	// the date as written.
	evening := time.Date(2027, 1, 5, 22, 0, 0, 0, time.FixedZone("", -6*3600))
	usecase := New(bond("MUDI 4.5", "S", "UDI"), udiStub(func(date time.Time) (decimal.Decimal, error) {
		require.Equal(t, settlement, date)
		return decimal.RequireFromString("8.123456"), nil
	}))
	for _, date := range []time.Time{settlement, evening} {
		result, err := usecase.Execute(t.Context(), Command{SettlementDate: date, Yield: yield})
		require.NoError(t, err)
		clean := decimal.RequireFromString(result.CleanPrice)
		mxn := decimal.RequireFromString(result.MXNValue)
		require.InDelta(t, clean.Mul(decimal.RequireFromString("8.123456")).InexactFloat64(), mxn.InexactFloat64(), 0.000005)
	}
}

func TestPriceOfPesoBondNeedsNoQuote(t *testing.T) {
	result, err := New(bond("MBONO 8", "M", "MXN"), nil).Execute(t.Context(), Command{SettlementDate: settlement, Yield: yield})
	require.NoError(t, err)
	require.Equal(t, result.CleanPrice, result.MXNValue)
}

func TestPriceOfUDIBondWithoutQuoteHasNoPesoValue(t *testing.T) {
	noQuote := udiStub(func(time.Time) (decimal.Decimal, error) { return decimal.Zero, domainerrors.ErrUDIQuoteNotFound })
	result, err := New(bond("MUDI 4.5", "S", "UDI"), noQuote).Execute(t.Context(), Command{SettlementDate: settlement, Yield: yield})
	require.NoError(t, err)
	require.NotEmpty(t, result.CleanPrice)
	require.Empty(t, result.MXNValue)
}

func TestPriceErrors(t *testing.T) {
	quoteErr := errors.New("connection refused")
	failing := udiStub(func(time.Time) (decimal.Decimal, error) { return decimal.Zero, quoteErr })
	_, err := New(bond("MUDI 4.5", "S", "UDI"), failing).Execute(t.Context(), Command{SettlementDate: settlement, Yield: yield})
	require.ErrorIs(t, err, quoteErr)

	_, err = New(bondStub{err: domainerrors.ErrSecurityNotFound}, nil).Execute(t.Context(), Command{SettlementDate: settlement, Yield: yield})
	require.ErrorIs(t, err, domainerrors.ErrSecurityNotFound)
}
