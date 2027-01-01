package api

import (
	"context"
	"fmt"
	"strconv"
	"time"

	calculatorapi "github.com/victorinolavida/calculator/api"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
)

// calculatorAdapter implements the gateway calculator port with the calculator
// module.
type calculatorAdapter struct{ calculator *calculatorapi.Module }

var _ ports.CalculatorService = calculatorAdapter{}

func (a calculatorAdapter) Price(ctx context.Context, req dtos.PriceRequest) (dtos.PriceResponse, error) {
	res, err := a.calculator.Price(ctx, calculatorapi.PriceRequest(req))
	if err != nil {
		return dtos.PriceResponse{}, err
	}
	return dtos.PriceResponse(res), nil
}

func (a calculatorAdapter) Yield(ctx context.Context, req dtos.YieldRequest) (float64, error) {
	res, err := a.calculator.Yield(ctx, calculatorapi.YieldRequest(req))
	if err != nil {
		return 0, err
	}
	yield, err := strconv.ParseFloat(res, 64)
	if err != nil {
		return 0, fmt.Errorf("parse yield: %w", err)
	}
	return yield, nil
}

func (a calculatorAdapter) Cashflows(ctx context.Context, req dtos.CashflowsRequest) ([]dtos.CashFlow, error) {
	res, err := a.calculator.Cashflows(ctx, calculatorapi.CashflowsRequest(req))
	if err != nil {
		return nil, err
	}
	flows := make([]dtos.CashFlow, 0, len(res))
	for _, flow := range res {
		flows = append(flows, dtos.CashFlow{Date: flow.Date.Format(time.RFC3339), Amount: flow.Amount})
	}
	return flows, nil
}

func (calculatorAdapter) Close() error { return nil }
