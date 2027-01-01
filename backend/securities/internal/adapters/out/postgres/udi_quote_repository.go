package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/victorinolavida/securities/internal/adapters/out/postgres/sqlc"
	"github.com/victorinolavida/securities/internal/application/ports"
	"github.com/victorinolavida/securities/internal/domain"
	"github.com/victorinolavida/securities/internal/domainerrors"
)

type UDIQuoteRepo struct {
	queries *sqlc.Queries
}

func NewUDIQuoteRepo(pool *pgxpool.Pool) *UDIQuoteRepo {
	return &UDIQuoteRepo{queries: sqlc.New(pool)}
}

var _ ports.UDIQuoteRepository = (*UDIQuoteRepo)(nil)

func (repo *UDIQuoteRepo) GetByDate(ctx context.Context, date time.Time) (*domain.UDIQuote, error) {
	row, err := repo.queries.GetUDIValue(ctx, pgtype.Date{Time: date, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domainerrors.ErrUDIQuoteNotFound
	}
	if err != nil {
		return nil, err
	}
	value, err := decimal.NewFromString(row.Value)
	if err != nil {
		return nil, fmt.Errorf("parse UDI value: %w", err)
	}
	return domain.NewUDIQuote(row.Date.Time, value)
}
