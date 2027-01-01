package calculateprice

import (
	"context"

	"github.com/victorinolavida/calculator/internal/application/ports"
	"github.com/victorinolavida/calculator/internal/domain"
)

const resultDecimals = 6

type Usecase struct {
	securities ports.SecurityProvider
	udi        ports.UDIProvider
}

func New(securities ports.SecurityProvider, udi ports.UDIProvider) *Usecase {
	return &Usecase{securities: securities, udi: udi}
}

// Execute prices a bond from its yield. UDI bonds also need the UDI quote of
// the settlement date to express the price in pesos.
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
	mxn := price.Clean
	if bond.IsUDILinked() {
		value, err := u.udi.GetUDIValue(ctx, domain.CalendarDate(cmd.SettlementDate))
		if err != nil {
			return Result{}, err
		}
		mxn = price.Clean.Mul(value)
	}
	return Result{
		CleanPrice:      price.Clean.Round(resultDecimals).String(),
		AccruedInterest: price.AccruedInterest.Round(resultDecimals).String(),
		DirtyPrice:      price.Dirty.Round(resultDecimals).String(),
		MXNValue:        mxn.Round(resultDecimals).String(),
	}, nil
}
