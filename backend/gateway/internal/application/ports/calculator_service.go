package ports

import (
	"context"

	"github.com/victorinolavida/gateway/internal/application/dtos"
)

type CalculatorService interface {
	Price(ctx context.Context, req dtos.PriceRequest) (dtos.PriceResponse, error)
	Yield(ctx context.Context, req dtos.YieldRequest) (float64, error)
	Cashflows(ctx context.Context, req dtos.CashflowsRequest) ([]dtos.CashFlow, error)
	Close() error
}
