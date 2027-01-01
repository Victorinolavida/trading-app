package api

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/domain"
)

// The interfaces below are what orders needs from other bounded contexts. They
// are declared here so that orders does not import those modules.

// UserInfo is the user data orders needs.
type UserInfo struct {
	ID        uuid.UUID
	FirstName string
	LastName  string
	Email     string
}

// UserProvider looks up traders.
type UserProvider interface {
	GetByID(ctx context.Context, id uuid.UUID) (UserInfo, error)
}

// SecurityInfo is the security data orders needs.
type SecurityInfo struct {
	ID           uuid.UUID
	ISIN         string
	Name         string
	SecurityType string
	Serie        string
	NominalValue decimal.Decimal
	Currency     string
	Fx           decimal.Decimal
	Enable       bool
}

// SecurityProvider looks up securities.
type SecurityProvider interface {
	GetByID(ctx context.Context, id uuid.UUID) (SecurityInfo, error)
	GetByISIN(ctx context.Context, isin string) (SecurityInfo, error)
}

// Calculator converts between the price and the yield of a limit order.
type Calculator interface {
	CleanPrice(ctx context.Context, securityID string, settlement time.Time, yield string) (string, error)
	Yield(ctx context.Context, securityID string, settlement time.Time, cleanPrice string) (string, error)
}

// NotificationReceiver stores the order events shown to users. It must accept
// the same event twice, and return an InvalidArgument error for one it can never
// store; other errors are retried.
type NotificationReceiver interface {
	Receive(ctx context.Context, routingKey string, event []byte) error
}

type userAdapter struct{ provider UserProvider }

func (a userAdapter) GetByID(ctx context.Context, id uuid.UUID) (*ports.UserInfo, error) {
	user, err := a.provider.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	info := ports.UserInfo(user)
	return &info, nil
}

func (a userAdapter) Whoami(ctx context.Context, id uuid.UUID) (*ports.UserInfo, error) {
	return a.GetByID(ctx, id)
}

type securityAdapter struct{ provider SecurityProvider }

func (a securityAdapter) GetByID(ctx context.Context, id uuid.UUID) (*ports.SecurityInfo, error) {
	security, err := a.provider.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return toPortSecurity(security), nil
}

func (a securityAdapter) GetByISIN(ctx context.Context, isin string) (*ports.SecurityInfo, error) {
	security, err := a.provider.GetByISIN(ctx, isin)
	if err != nil {
		return nil, err
	}
	return toPortSecurity(security), nil
}

func toPortSecurity(security SecurityInfo) *ports.SecurityInfo {
	return &ports.SecurityInfo{
		ID:           security.ID,
		PublicID:     security.ID,
		ISIN:         security.ISIN,
		Name:         security.Name,
		SecurityType: security.SecurityType,
		Serie:        security.Serie,
		NominalValue: toDecimal(security.NominalValue),
		Currency:     security.Currency,
		Fx:           toDecimal(security.Fx),
		Enable:       security.Enable,
	}
}

func toDecimal(value decimal.Decimal) domain.Decimal {
	return domain.Decimal(value.Mul(decimal.NewFromInt(int64(domain.DecimalScale))).Round(0).IntPart())
}

type calculatorAdapter struct{ calculator Calculator }

func (a calculatorAdapter) Calculate(ctx context.Context, securityID, settlement, field, value string) (string, error) {
	date, err := time.Parse(time.RFC3339, settlement)
	if err != nil {
		return "", fmt.Errorf("invalid settlement date: %w", err)
	}
	if field == "yield" {
		return a.calculator.CleanPrice(ctx, securityID, date, value)
	}
	return a.calculator.Yield(ctx, securityID, date, value)
}
