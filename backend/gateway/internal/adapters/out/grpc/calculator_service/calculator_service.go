package calculatorservice

import (
	"context"
	"fmt"
	"strconv"

	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	pkgconfig "github.com/victorinolavida/pkg/config"
	grpcclient "github.com/victorinolavida/pkg/grpc_client"
	calculatorpb "github.com/victorinolavida/proto/calculator"
)

type CalculatorService struct {
	client calculatorpb.CalculatorServiceClient
	grpc   *grpcclient.GRPCClient
}

var _ ports.CalculatorService = (*CalculatorService)(nil)

func NewCalculatorService(conf pkgconfig.GRPCClient) (*CalculatorService, error) {
	grpcClient, err := grpcclient.NewGRPCClient(conf)
	if err != nil {
		return nil, err
	}
	return &CalculatorService{
		grpc:   grpcClient,
		client: calculatorpb.NewCalculatorServiceClient(grpcClient.Client),
	}, nil
}

func (serv *CalculatorService) Close() error {
	return serv.grpc.Close()
}

func (serv *CalculatorService) Price(ctx context.Context, req dtos.PriceRequest) (dtos.PriceResponse, error) {
	result, err := serv.client.Price(ctx, &calculatorpb.PriceRequest{
		SecurityId:     req.SecurityID,
		SettlementDate: req.SettlementDate,
		Yield:          req.Yield,
	})
	if err != nil {
		return dtos.PriceResponse{}, err
	}
	return dtos.PriceResponse{
		CleanPrice:      result.GetCleanPrice(),
		AccruedInterest: result.GetAccruedInterest(),
		DirtyPrice:      result.GetDirtyPrice(),
		MXNValue:        result.GetMxnValue(),
	}, nil
}

func (serv *CalculatorService) Yield(ctx context.Context, req dtos.YieldRequest) (float64, error) {
	result, err := serv.client.Yield(ctx, &calculatorpb.YieldRequest{
		SecurityId:     req.SecurityID,
		SettlementDate: req.SettlementDate,
		CleanPrice:     req.CleanPrice,
	})
	if err != nil {
		return 0, err
	}
	yield, err := strconv.ParseFloat(result.GetYield(), 64)
	if err != nil {
		return 0, fmt.Errorf("parse yield: %w", err)
	}
	return yield, nil
}

func (serv *CalculatorService) Cashflows(ctx context.Context, req dtos.CashflowsRequest) ([]dtos.CashFlow, error) {
	result, err := serv.client.Cashflows(ctx, &calculatorpb.CashflowsRequest{
		SecurityId:     req.SecurityID,
		SettlementDate: req.SettlementDate,
	})
	if err != nil {
		return nil, err
	}
	flows := make([]dtos.CashFlow, 0, len(result.GetCashflows()))
	for _, flow := range result.GetCashflows() {
		flows = append(flows, dtos.CashFlow{Date: flow.GetDate(), Amount: flow.GetAmount()})
	}
	return flows, nil
}
