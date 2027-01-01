// Package api is the public boundary of the calculator bounded context.
package api

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/victorinolavida/calculator/internal/application/ports"
	calculateprice "github.com/victorinolavida/calculator/internal/application/usecases/calculate_price"
	calculateyield "github.com/victorinolavida/calculator/internal/application/usecases/calculate_yield"
	getcashflows "github.com/victorinolavida/calculator/internal/application/usecases/get_cashflows"
	"github.com/victorinolavida/calculator/internal/domain"
	"github.com/victorinolavida/calculator/internal/domainerrors"
	"github.com/victorinolavida/pkg/apperror"
)

// PriceRequest asks for the price of a bond. The settlement date uses RFC 3339,
// and the yield is a fraction: 0.085 is 8.5%.
type PriceRequest struct {
	SecurityID     string
	SettlementDate string
	Yield          string
}

// PriceResult holds the prices of a bond. MXNValue is empty when a UDI bond has
// no quote for the settlement date.
type PriceResult struct {
	CleanPrice      string
	AccruedInterest string
	DirtyPrice      string
	MXNValue        string
}

// YieldRequest asks for the annual yield of a clean price.
type YieldRequest struct {
	SecurityID     string
	SettlementDate string
	CleanPrice     string
}

// CashflowsRequest asks for the payments still to be made. An empty settlement
// date means today.
type CashflowsRequest struct {
	SecurityID     string
	SettlementDate string
}

// CashFlow is one payment of a bond.
type CashFlow struct {
	Date   time.Time
	Amount string
}

// Security is the reference data the calculator needs about a bond.
type Security struct {
	Name         string
	Type         string
	Currency     string
	MaturityDate time.Time
	NominalValue string
}

// SecurityProvider is what the calculator needs from the securities module. Both
// methods return an apperror.NotFound error when there is no such data.
type SecurityProvider interface {
	GetSecurity(ctx context.Context, id uuid.UUID) (Security, error)
	GetUDIValue(ctx context.Context, date time.Time) (decimal.Decimal, error)
}

// Module is the in-process calculator module.
type Module struct {
	price     *calculateprice.Usecase
	yield     *calculateyield.Usecase
	cashflows *getcashflows.Usecase
}

// New wires the calculator module on top of the securities provider.
func New(securities SecurityProvider) *Module {
	adapter := securitiesAdapter{securities}
	return &Module{
		price:     calculateprice.New(adapter, adapter),
		yield:     calculateyield.New(adapter),
		cashflows: getcashflows.New(adapter),
	}
}

// Price calculates the prices of a bond from its yield.
func (m *Module) Price(ctx context.Context, req PriceRequest) (PriceResult, error) {
	id, date, err := parseInput(req.SecurityID, req.SettlementDate)
	if err != nil {
		return PriceResult{}, mapError(err)
	}
	yield, err := decimal.NewFromString(req.Yield)
	if err != nil {
		return PriceResult{}, mapError(domainerrors.ErrInvalidYield)
	}
	result, err := m.price.Execute(ctx, calculateprice.Command{SecurityID: id, SettlementDate: date, Yield: yield})
	if err != nil {
		return PriceResult{}, mapError(err)
	}
	return PriceResult(result), nil
}

// Yield solves the annual yield of a bond from its clean price.
func (m *Module) Yield(ctx context.Context, req YieldRequest) (string, error) {
	id, date, err := parseInput(req.SecurityID, req.SettlementDate)
	if err != nil {
		return "", mapError(err)
	}
	price, err := decimal.NewFromString(req.CleanPrice)
	if err != nil {
		return "", mapError(domainerrors.ErrInvalidCleanPrice)
	}
	result, err := m.yield.Execute(ctx, calculateyield.Command{SecurityID: id, SettlementDate: date, CleanPrice: price})
	if err != nil {
		return "", mapError(err)
	}
	return result.Yield, nil
}

// Cashflows returns the coupons and the principal still to be paid.
func (m *Module) Cashflows(ctx context.Context, req CashflowsRequest) ([]CashFlow, error) {
	if req.SettlementDate == "" {
		req.SettlementDate = time.Now().UTC().Format(time.RFC3339)
	}
	id, date, err := parseInput(req.SecurityID, req.SettlementDate)
	if err != nil {
		return nil, mapError(err)
	}
	result, err := m.cashflows.Execute(ctx, getcashflows.Command{SecurityID: id, SettlementDate: date})
	if err != nil {
		return nil, mapError(err)
	}
	flows := make([]CashFlow, 0, len(result.CashFlows))
	for _, flow := range result.CashFlows {
		flows = append(flows, CashFlow(flow))
	}
	return flows, nil
}

func parseInput(securityID, settlementDate string) (uuid.UUID, time.Time, error) {
	id, err := uuid.Parse(securityID)
	if err != nil {
		return uuid.Nil, time.Time{}, domainerrors.ErrInvalidSecurityID
	}
	date, err := time.Parse(time.RFC3339, settlementDate)
	if err != nil {
		return uuid.Nil, time.Time{}, domainerrors.ErrInvalidSettlementDate
	}
	return id, date, nil
}

// mapError treats an unknown security as an invalid argument, like the gRPC
// handler does: the calculation is not a resource that can be missing.
func mapError(err error) error {
	if domainerrors.IsNotComputable(err) {
		return apperror.Wrap(apperror.InvalidArgument, err.Error(), err)
	}
	return apperror.Wrap(apperror.Internal, "calculation failed", err)
}

// securitiesAdapter implements the calculator's ports with the provider.
type securitiesAdapter struct{ provider SecurityProvider }

var (
	_ ports.SecurityProvider = securitiesAdapter{}
	_ ports.UDIProvider      = securitiesAdapter{}
)

func (a securitiesAdapter) GetBond(ctx context.Context, id uuid.UUID) (*domain.Bond, error) {
	security, err := a.provider.GetSecurity(ctx, id)
	if apperror.KindOf(err) == apperror.NotFound {
		return nil, domainerrors.ErrSecurityNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get security: %w", err)
	}
	nominal, err := domain.ParseDecimal(security.NominalValue)
	if err != nil {
		// Not wrapped: bad reference data is not the caller's mistake.
		return nil, fmt.Errorf("security nominal value: %v", err)
	}
	return domain.NewBond(id, security.Name, security.Type, security.Currency, security.MaturityDate, nominal), nil
}

func (a securitiesAdapter) GetUDIValue(ctx context.Context, date time.Time) (decimal.Decimal, error) {
	value, err := a.provider.GetUDIValue(ctx, date)
	if apperror.KindOf(err) == apperror.NotFound {
		return decimal.Zero, domainerrors.ErrUDIQuoteNotFound
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("get UDI quote: %w", err)
	}
	return value, nil
}
