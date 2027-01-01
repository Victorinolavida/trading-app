package getcashflows

import (
	"context"
	"time"

	"github.com/victorinolavida/calculator/internal/application/ports"
)

type Usecase struct {
	securities ports.SecurityProvider
}

func New(securities ports.SecurityProvider) *Usecase {
	return &Usecase{securities: securities}
}

// Execute returns the coupons and the principal still to be paid.
func (u *Usecase) Execute(ctx context.Context, cmd Command) (Result, error) {
	settlement := cmd.SettlementDate
	if settlement.IsZero() {
		settlement = time.Now().UTC()
	}
	bond, err := u.securities.GetBond(ctx, cmd.SecurityID)
	if err != nil {
		return Result{}, err
	}
	schedule, err := bond.Schedule(settlement)
	if err != nil {
		return Result{}, err
	}
	result := Result{CashFlows: make([]CashFlow, 0, len(schedule.CashFlows))}
	for _, flow := range schedule.CashFlows {
		result.CashFlows = append(result.CashFlows, CashFlow{Date: flow.Date, Amount: flow.Amount.String()})
	}
	return result, nil
}
