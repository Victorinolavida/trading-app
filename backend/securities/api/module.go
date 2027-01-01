// Package api is the public boundary of the securities bounded context.
package api

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/victorinolavida/pkg/apperror"
	"github.com/victorinolavida/securities/internal/adapters/out/postgres"
	"github.com/victorinolavida/securities/internal/application/ports"
	getenablesecurities "github.com/victorinolavida/securities/internal/application/usecases/get_enable_securities"
	getsecurities "github.com/victorinolavida/securities/internal/application/usecases/get_securities"
	getsecuritybyparams "github.com/victorinolavida/securities/internal/application/usecases/get_security_by_params"
	getudiquote "github.com/victorinolavida/securities/internal/application/usecases/get_udi_quote"
	"github.com/victorinolavida/securities/internal/domain"
	"github.com/victorinolavida/securities/internal/domainerrors"
)

// Schema is the Postgres schema owned by this module.
const Schema = "securities"

// Security is the security representation exposed across module boundaries.
// Dates use the YYYY-MM-DD format.
type Security struct {
	ID           string
	Isin         string
	Name         string
	Type         string
	Serie        string
	IssueDate    string
	MaturityDate string
	NominalValue string
	Currency     string
	Fx           string
	Enable       bool
}

// Filter selects securities. Empty fields are ignored.
type Filter struct {
	ID             string
	Isin           string
	Name           string
	Query          string
	Serie          string
	SecurityType   string
	IssueAfter     time.Time
	IssueBefore    time.Time
	MaturityAfter  time.Time
	MaturityBefore time.Time
}

// Module is the in-process securities module.
type Module struct {
	list       *getsecurities.Usecase
	get        *getsecuritybyparams.Usecase
	getEnabled *getenablesecurities.Usecase
	udiQuote   *getudiquote.Usecase
}

// New wires the securities module on top of a pool bound to its schema.
func New(pool *pgxpool.Pool) *Module {
	repo := postgres.NewSecurityRepo(pool)
	return &Module{
		list:       getsecurities.New(repo),
		get:        getsecuritybyparams.New(repo),
		getEnabled: getenablesecurities.New(repo),
		udiQuote:   getudiquote.New(postgres.NewUDIQuoteRepo(pool)),
	}
}

// List returns the securities matching the filter.
func (m *Module) List(ctx context.Context, filter Filter) ([]Security, error) {
	params := ports.Params{
		Name:  filter.Name,
		Query: filter.Query,
		TimeFilters: ports.TimeFilters{
			IssueAfter:     filter.IssueAfter,
			IssueBefore:    filter.IssueBefore,
			MaturityAfter:  filter.MaturityAfter,
			MaturityBefore: filter.MaturityBefore,
		},
	}
	if filter.ID != "" {
		id, err := uuid.Parse(strings.TrimSpace(filter.ID))
		if err != nil {
			return nil, apperror.New(apperror.InvalidArgument, "invalid id")
		}
		params.IDs = uuid.UUIDs{id}
	}
	if filter.Isin != "" {
		params.ISINs = []string{filter.Isin}
	}
	if filter.Serie != "" {
		params.Serie = []string{filter.Serie}
	}
	if filter.SecurityType != "" {
		params.SecurityTypes = []domain.SecurityType{domain.SecurityType(filter.SecurityType)}
	}

	res, err := m.list.Execute(ctx, params)
	if err != nil {
		return nil, mapError(err)
	}
	securities := make([]Security, 0, len(res.Results))
	for _, s := range res.Results {
		securities = append(securities, Security(s))
	}
	return securities, nil
}

// Get returns the first security matching the filter. Name and Query are
// matched against the ISIN.
func (m *Module) Get(ctx context.Context, filter Filter) (Security, error) {
	cmd := getsecuritybyparams.Command{
		ID:             strings.TrimSpace(filter.ID),
		ISIN:           strings.TrimSpace(filter.Isin),
		Serie:          strings.TrimSpace(filter.Serie),
		SecurityType:   strings.TrimSpace(filter.SecurityType),
		IssueAfter:     filter.IssueAfter,
		IssueBefore:    filter.IssueBefore,
		MaturityAfter:  filter.MaturityAfter,
		MaturityBefore: filter.MaturityBefore,
	}
	if filter.Name != "" {
		cmd.ISIN = strings.TrimSpace(filter.Name)
	}
	if filter.Query != "" {
		cmd.ISIN = strings.TrimSpace(filter.Query)
	}
	if cmd.ID != "" {
		if _, err := uuid.Parse(cmd.ID); err != nil {
			return Security{}, apperror.New(apperror.InvalidArgument, "invalid id")
		}
	}

	res, err := m.get.Execute(ctx, cmd)
	if err != nil {
		return Security{}, mapError(err)
	}
	if res.Security.ID == "" && res.Security.Isin == "" {
		return Security{}, mapError(domainerrors.ErrSecurityNotFound)
	}
	return Security(res.Security), nil
}

// ListEnabled returns every enabled security.
func (m *Module) ListEnabled(ctx context.Context) ([]Security, error) {
	res, err := m.getEnabled.Execute(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	securities := make([]Security, 0, len(res.Results))
	for _, s := range res.Results {
		securities = append(securities, Security(s))
	}
	return securities, nil
}

// UDIValue returns the UDI quote published for a calendar date. A date without
// one is an apperror.NotFound error.
func (m *Module) UDIValue(ctx context.Context, date time.Time) (decimal.Decimal, error) {
	quote, err := m.udiQuote.Execute(ctx, date)
	if err != nil {
		return decimal.Zero, mapError(err)
	}
	return decimal.NewFromString(quote.Value)
}

func mapError(err error) error {
	switch {
	case errors.Is(err, domainerrors.ErrSecurityNotFound),
		errors.Is(err, domainerrors.ErrUDIQuoteNotFound):
		return apperror.Wrap(apperror.NotFound, err.Error(), err)
	case errors.Is(err, domainerrors.ErrInvalidQuoteDate):
		return apperror.Wrap(apperror.InvalidArgument, err.Error(), err)
	default:
		return apperror.Wrap(apperror.Internal, "securities request failed", err)
	}
}
