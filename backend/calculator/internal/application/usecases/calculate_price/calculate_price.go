package calculateprice

import (
	"context"
	"errors"

	"github.com/victorinolavida/calculator/internal/application/ports"
	"github.com/victorinolavida/calculator/internal/domain"
	"github.com/victorinolavida/calculator/internal/domainerrors"
)

const resultDecimals = 6

type Usecase struct {
	securities ports.SecurityProvider
	udi        ports.UDIProvider
}

func New(securities ports.SecurityProvider, udi ports.UDIProvider) *Usecase {
	return &Usecase{securities: securities, udi: udi}
}

// Execute prices a bond from its yield. The UDI quote only converts the price
// of UDI bonds to pesos, so without one the result just has no MXNValue.
func (u *Usecase) Execute(ctx context.Context, cmd Command) (Result, error) {
	bond, err := u.securities.GetBond(ctx, cmd.SecurityID)
	if err != nil {
		return Result{}, err
	}
	schedule, err := bond.Schedule(cmd.SettlementDate)
	if err != nil {
		return Result{}, err
	}
	price, err := schedule.Price(cmd.SettlementDate, cmd.Yield)
	if err != nil {
		return Result{}, err
	}
	mxn := price.Clean.Round(resultDecimals).String()
	if bond.IsUDILinked() {
		value, err := u.udi.GetUDIValue(ctx, domain.CalendarDate(cmd.SettlementDate))
		switch {
		case errors.Is(err, domainerrors.ErrUDIQuoteNotFound):
			mxn = ""
		case err != nil:
			return Result{}, err
		default:
			mxn = price.Clean.Mul(value).Round(resultDecimals).String()
		}
	}
	return Result{
		CleanPrice:      price.Clean.Round(resultDecimals).String(),
		AccruedInterest: price.AccruedInterest.Round(resultDecimals).String(),
		DirtyPrice:      price.Dirty.Round(resultDecimals).String(),
		MXNValue:        mxn,
	}, nil
}
