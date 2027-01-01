package grpc

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	calculateprice "github.com/victorinolavida/calculator/internal/application/usecases/calculate_price"
	calculateyield "github.com/victorinolavida/calculator/internal/application/usecases/calculate_yield"
	getcashflows "github.com/victorinolavida/calculator/internal/application/usecases/get_cashflows"
	"github.com/victorinolavida/calculator/internal/domainerrors"
	calculatorpb "github.com/victorinolavida/proto/calculator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CalculatorGRPCHandler struct {
	calculatorpb.UnimplementedCalculatorServiceServer
	price     *calculateprice.Usecase
	yield     *calculateyield.Usecase
	cashflows *getcashflows.Usecase
}

func NewCalculatorGRPCHandler(
	price *calculateprice.Usecase,
	yield *calculateyield.Usecase,
	cashflows *getcashflows.Usecase,
) *CalculatorGRPCHandler {
	return &CalculatorGRPCHandler{price: price, yield: yield, cashflows: cashflows}
}

func toGRPCError(err error) error {
	// An unknown security or a missing quote is a problem with the arguments:
	// the calculation itself is not a resource that can be missing.
	if domainerrors.IsNotComputable(err) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	slog.Error("calculation failed", slog.Any("error", err))
	// Tell the caller when it is worth trying again.
	switch code := status.Code(err); code {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
		return status.Error(code, "securities service unavailable")
	default:
		// don't leak internal errors to the client
		return status.Error(codes.Internal, "internal error")
	}
}

func parseSecurityID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, domainerrors.ErrInvalidSecurityID
	}
	return id, nil
}

func parseSettlementDate(value string) (time.Time, error) {
	date, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, domainerrors.ErrInvalidSettlementDate
	}
	return date, nil
}

func (h *CalculatorGRPCHandler) Price(ctx context.Context, req *calculatorpb.PriceRequest) (*calculatorpb.PriceResponse, error) {
	id, err := parseSecurityID(req.GetSecurityId())
	if err != nil {
		return nil, toGRPCError(err)
	}
	date, err := parseSettlementDate(req.GetSettlementDate())
	if err != nil {
		return nil, toGRPCError(err)
	}
	yield, err := decimal.NewFromString(req.GetYield())
	if err != nil {
		return nil, toGRPCError(domainerrors.ErrInvalidYield)
	}
	result, err := h.price.Execute(ctx, calculateprice.Command{SecurityID: id, SettlementDate: date, Yield: yield})
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &calculatorpb.PriceResponse{
		CleanPrice:      result.CleanPrice,
		AccruedInterest: result.AccruedInterest,
		DirtyPrice:      result.DirtyPrice,
		MxnValue:        result.MXNValue,
	}, nil
}

func (h *CalculatorGRPCHandler) Yield(ctx context.Context, req *calculatorpb.YieldRequest) (*calculatorpb.YieldResponse, error) {
	id, err := parseSecurityID(req.GetSecurityId())
	if err != nil {
		return nil, toGRPCError(err)
	}
	date, err := parseSettlementDate(req.GetSettlementDate())
	if err != nil {
		return nil, toGRPCError(err)
	}
	price, err := decimal.NewFromString(req.GetCleanPrice())
	if err != nil {
		return nil, toGRPCError(domainerrors.ErrInvalidCleanPrice)
	}
	result, err := h.yield.Execute(ctx, calculateyield.Command{SecurityID: id, SettlementDate: date, CleanPrice: price})
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &calculatorpb.YieldResponse{Yield: result.Yield}, nil
}

func (h *CalculatorGRPCHandler) Cashflows(ctx context.Context, req *calculatorpb.CashflowsRequest) (*calculatorpb.CashflowsResponse, error) {
	id, err := parseSecurityID(req.GetSecurityId())
	if err != nil {
		return nil, toGRPCError(err)
	}
	cmd := getcashflows.Command{SecurityID: id}
	if req.GetSettlementDate() != "" {
		if cmd.SettlementDate, err = parseSettlementDate(req.GetSettlementDate()); err != nil {
			return nil, toGRPCError(err)
		}
	}
	result, err := h.cashflows.Execute(ctx, cmd)
	if err != nil {
		return nil, toGRPCError(err)
	}
	flows := make([]*calculatorpb.CashFlow, 0, len(result.CashFlows))
	for _, flow := range result.CashFlows {
		flows = append(flows, &calculatorpb.CashFlow{Date: flow.Date.Format(time.RFC3339), Amount: flow.Amount})
	}
	return &calculatorpb.CashflowsResponse{Cashflows: flows}, nil
}
