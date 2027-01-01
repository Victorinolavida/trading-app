package securities

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/victorinolavida/calculator/internal/application/ports"
	"github.com/victorinolavida/calculator/internal/domain"
	"github.com/victorinolavida/calculator/internal/domainerrors"
	securitypb "github.com/victorinolavida/proto/security"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Service reads bonds and UDI quotes from the securities service.
type Service struct {
	client securitypb.AuthServiceClient
}

func New(conn grpc.ClientConnInterface) *Service {
	return &Service{client: securitypb.NewAuthServiceClient(conn)}
}

var (
	_ ports.SecurityProvider = (*Service)(nil)
	_ ports.UDIProvider      = (*Service)(nil)
)

func (s *Service) GetBond(ctx context.Context, publicID uuid.UUID) (*domain.Bond, error) {
	res, err := s.client.GetByParams(ctx, &securitypb.ListSecuritiesRequest{Id: publicID.String()})
	if status.Code(err) == codes.NotFound {
		return nil, domainerrors.ErrSecurityNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get security: %w", err)
	}
	if !res.GetMaturityDate().IsValid() {
		return nil, errors.New("security maturity date is invalid")
	}
	nominal, err := domain.ParseDecimal(strconv.FormatFloat(res.GetNominalValue(), 'f', -1, 64))
	if err != nil {
		// Not wrapped: bad reference data is not the caller's mistake.
		return nil, fmt.Errorf("security nominal value: %v", err)
	}
	return domain.NewBond(publicID, res.GetName(), res.GetSecurityType(), res.GetCurrency(), res.GetMaturityDate().AsTime(), nominal), nil
}

func (s *Service) GetUDIValue(ctx context.Context, date time.Time) (decimal.Decimal, error) {
	res, err := s.client.GetUDIQuote(ctx, &securitypb.GetUDIQuoteRequest{Date: date.Format(time.DateOnly)})
	if status.Code(err) == codes.NotFound {
		return decimal.Zero, domainerrors.ErrUDIQuoteNotFound
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("get UDI quote: %w", err)
	}
	value, err := decimal.NewFromString(res.GetValue())
	if err != nil {
		return decimal.Zero, fmt.Errorf("parse UDI quote: %w", err)
	}
	if !value.IsPositive() {
		return decimal.Zero, fmt.Errorf("UDI quote must be positive, got %s", value)
	}
	return value, nil
}
