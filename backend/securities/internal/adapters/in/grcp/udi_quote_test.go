package grcp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	securitypb "github.com/victorinolavida/proto/security"
	"github.com/victorinolavida/securities/internal/application/ports"
	getsecuritybyparams "github.com/victorinolavida/securities/internal/application/usecases/get_security_by_params"
	getudiquote "github.com/victorinolavida/securities/internal/application/usecases/get_udi_quote"
	"github.com/victorinolavida/securities/internal/domain"
	"github.com/victorinolavida/securities/internal/domainerrors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type quoteRepo func(time.Time) (*domain.UDIQuote, error)

func (f quoteRepo) GetByDate(_ context.Context, date time.Time) (*domain.UDIQuote, error) {
	return f(date)
}

type emptySecurityRepo struct{ ports.SecurityRepository }

func (emptySecurityRepo) GetByID(context.Context, uuid.UUID) (*domain.Security, error) {
	return nil, domainerrors.ErrSecurityNotFound
}

func TestGetUDIQuote(t *testing.T) {
	quoted := quoteRepo(func(date time.Time) (*domain.UDIQuote, error) {
		return domain.NewUDIQuote(date, decimal.RequireFromString("8.123456"))
	})
	failing := func(err error) quoteRepo {
		return func(time.Time) (*domain.UDIQuote, error) { return nil, err }
	}
	for _, tc := range []struct {
		name, date string
		repo       quoteRepo
		want       codes.Code
	}{
		{"quoted", "2026-11-19", quoted, codes.OK},
		{"no quote", "2026-11-19", failing(domainerrors.ErrUDIQuoteNotFound), codes.NotFound},
		{"database down", "2026-11-19", failing(errors.New("secret detail")), codes.Internal},
		{"with time", "2026-11-19T00:00:00Z", quoted, codes.InvalidArgument},
		{"empty", "", quoted, codes.InvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewSecurityGRPCHandler(nil, nil, nil, getudiquote.New(tc.repo))
			res, err := h.GetUDIQuote(t.Context(), &securitypb.GetUDIQuoteRequest{Date: tc.date})
			if status.Code(err) != tc.want {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			if err != nil {
				if strings.Contains(err.Error(), "secret") {
					t.Fatalf("leaked an internal error: %v", err)
				}
				return
			}
			if res.GetDate() != tc.date || res.GetValue() != "8.123456" {
				t.Fatalf("got %v", res)
			}
		})
	}
}

func TestGetByParamsReportsUnknownSecurity(t *testing.T) {
	h := NewSecurityGRPCHandler(nil, nil, getsecuritybyparams.New(emptySecurityRepo{}), nil)
	_, err := h.GetByParams(t.Context(), &securitypb.ListSecuritiesRequest{Id: uuid.NewString()})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("got %v, want NotFound", err)
	}
}
