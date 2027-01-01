package main

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	usersapi "github.com/victorinolavida/auth/api"
	calculatorapi "github.com/victorinolavida/calculator/api"
	ordersapi "github.com/victorinolavida/orders/api"
	securitiesapi "github.com/victorinolavida/securities/api"
)

// The types below adapt one module to the interface another module declares, so
// that modules do not import each other.

type orderUsers struct{ users *usersapi.Module }

var _ ordersapi.UserProvider = orderUsers{}

func (p orderUsers) GetByID(ctx context.Context, id uuid.UUID) (ordersapi.UserInfo, error) {
	user, err := p.users.Whoami(ctx, id.String())
	if err != nil {
		return ordersapi.UserInfo{}, err
	}
	return ordersapi.UserInfo{ID: id, FirstName: user.FirstName, LastName: user.LastName, Email: user.Email}, nil
}

type orderSecurities struct{ securities *securitiesapi.Module }

var _ ordersapi.SecurityProvider = orderSecurities{}

func (p orderSecurities) GetByID(ctx context.Context, id uuid.UUID) (ordersapi.SecurityInfo, error) {
	return p.get(ctx, securitiesapi.Filter{ID: id.String()})
}

func (p orderSecurities) GetByISIN(ctx context.Context, isin string) (ordersapi.SecurityInfo, error) {
	return p.get(ctx, securitiesapi.Filter{Isin: isin})
}

func (p orderSecurities) get(ctx context.Context, filter securitiesapi.Filter) (ordersapi.SecurityInfo, error) {
	security, err := p.securities.Get(ctx, filter)
	if err != nil {
		return ordersapi.SecurityInfo{}, err
	}
	id, err := uuid.Parse(security.ID)
	if err != nil {
		return ordersapi.SecurityInfo{}, fmt.Errorf("security id: %w", err)
	}
	nominal, err := decimal.NewFromString(security.NominalValue)
	if err != nil {
		return ordersapi.SecurityInfo{}, fmt.Errorf("security nominal value: %w", err)
	}
	fx, err := decimal.NewFromString(security.Fx)
	if err != nil {
		return ordersapi.SecurityInfo{}, fmt.Errorf("security fx: %w", err)
	}
	return ordersapi.SecurityInfo{
		ID:           id,
		ISIN:         security.Isin,
		Name:         security.Name,
		SecurityType: security.Type,
		Serie:        security.Serie,
		NominalValue: nominal,
		Currency:     security.Currency,
		Fx:           fx,
		Enable:       security.Enable,
	}, nil
}

type orderCalculator struct{ calculator *calculatorapi.Module }

var _ ordersapi.Calculator = orderCalculator{}

func (p orderCalculator) CleanPrice(ctx context.Context, securityID, settlement, yield string) (string, error) {
	price, err := p.calculator.Price(ctx, calculatorapi.PriceRequest{SecurityID: securityID, SettlementDate: settlement, Yield: yield})
	return price.CleanPrice, err
}

func (p orderCalculator) Yield(ctx context.Context, securityID, settlement, cleanPrice string) (string, error) {
	return p.calculator.Yield(ctx, calculatorapi.YieldRequest{SecurityID: securityID, SettlementDate: settlement, CleanPrice: cleanPrice})
}

// calculatorSecurities provides both the bonds and the UDI quotes.
type calculatorSecurities struct{ securities *securitiesapi.Module }

var _ calculatorapi.SecurityProvider = calculatorSecurities{}

func (p calculatorSecurities) GetSecurity(ctx context.Context, id uuid.UUID) (calculatorapi.Security, error) {
	security, err := p.securities.Get(ctx, securitiesapi.Filter{ID: id.String()})
	if err != nil {
		return calculatorapi.Security{}, err
	}
	maturity, err := time.Parse(time.DateOnly, security.MaturityDate)
	if err != nil {
		return calculatorapi.Security{}, fmt.Errorf("security maturity date is invalid: %w", err)
	}
	return calculatorapi.Security{
		Name:         security.Name,
		Type:         security.Type,
		Currency:     security.Currency,
		MaturityDate: maturity,
		NominalValue: security.NominalValue,
	}, nil
}

func (p calculatorSecurities) GetUDIValue(ctx context.Context, date time.Time) (decimal.Decimal, error) {
	return p.securities.UDIValue(ctx, date)
}
