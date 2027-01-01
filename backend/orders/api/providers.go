package api

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/domain"
	"github.com/victorinolavida/orders/internal/domainerrors"
	"github.com/victorinolavida/pkg/apperror"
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

// SecurityProvider looks up securities. It returns an apperror.NotFound error for
// an unknown one.
type SecurityProvider interface {
	GetByID(ctx context.Context, id uuid.UUID) (SecurityInfo, error)
	GetByISIN(ctx context.Context, isin string) (SecurityInfo, error)
}

// Calculator converts between the price and the yield of a limit order. The
// settlement date uses RFC 3339. Input without a result is reported with an
// apperror.InvalidArgument error, whose message is shown to the trader.
type Calculator interface {
	CleanPrice(ctx context.Context, securityID, settlement, yield string) (string, error)
	Yield(ctx context.Context, securityID, settlement, cleanPrice string) (string, error)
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
		return nil, securityError(err)
	}
	return toPortSecurity(security), nil
}

func (a securityAdapter) GetByISIN(ctx context.Context, isin string) (*ports.SecurityInfo, error) {
	security, err := a.provider.GetByISIN(ctx, isin)
	if err != nil {
		return nil, securityError(err)
	}
	return toPortSecurity(security), nil
}

func securityError(err error) error {
	if apperror.KindOf(err) == apperror.NotFound {
		return domainerrors.ErrSecurityNotFound
	}
	return err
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

// Calculate returns the clean price of a yield, or the yield of a clean_price.
func (a calculatorAdapter) Calculate(ctx context.Context, securityID, settlement, field, value string) (string, error) {
	var result string
	var err error
	switch field {
	case "yield":
		result, err = a.calculator.CleanPrice(ctx, securityID, settlement, value)
	case "clean_price":
		result, err = a.calculator.Yield(ctx, securityID, settlement, value)
	default:
		return "", fmt.Errorf("calculator: unsupported field %q", field)
	}
	if err != nil {
		return "", calculatorError(err)
	}
	return result, nil
}

// calculatorError keeps the calculator's explanation when the input is at fault.
func calculatorError(err error) error {
	appErr, ok := apperror.As(err)
	if !ok {
		return err
	}
	switch appErr.Kind {
	case apperror.InvalidArgument:
		return fmt.Errorf("%w: %s", domainerrors.ErrNotComputable, appErr.Message)
	case apperror.Unavailable:
		return fmt.Errorf("%w: %s", domainerrors.ErrCalculatorUnavailable, appErr.Message)
	default:
		return err
	}
}
