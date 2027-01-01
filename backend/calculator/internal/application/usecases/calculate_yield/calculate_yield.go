package calculateyield

import (
	"context"

	"github.com/victorinolavida/calculator/internal/application/ports"
)

type Usecase struct {
	securities ports.SecurityProvider
}

func New(securities ports.SecurityProvider) *Usecase {
	return &Usecase{securities: securities}
}

// Execute solves the annual yield from a clean price in the bond's own currency.
func (u *Usecase) Execute(ctx context.Context, cmd Command) (Result, error) {
	bond, err := u.securities.GetBond(ctx, cmd.SecurityID)
	if err != nil {
		return Result{}, err
	}
	schedule, err := bond.Schedule(cmd.SettlementDate)
	if err != nil {
		return Result{}, err
	}
	yield, err := schedule.Yield(cmd.SettlementDate, cmd.CleanPrice)
	if err != nil {
		return Result{}, err
	}
	return Result{Yield: yield.String()}, nil
}
