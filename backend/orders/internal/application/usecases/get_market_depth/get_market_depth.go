package get_market_depth

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/domain"
	"github.com/victorinolavida/orders/internal/domainerrors"
)

type Usecase struct {
	orderRepo ports.OrderRepository
	cache     ports.MarketDepthCache
}

func New(orderRepo ports.OrderRepository, cache ports.MarketDepthCache) *Usecase {
	return &Usecase{
		orderRepo: orderRepo,
		cache:     cache,
	}
}

type Result struct {
	MarketDepth *domain.MarketDepth
}

func (u *Usecase) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.SecurityID == uuid.Nil {
		return Result{}, domainerrors.ErrInvalidSecurityID
	}

	cached, err := u.cache.GetMarketDepth(ctx, cmd.SecurityID)
	if err != nil {
		// The database can still answer when the cache cannot.
		slog.Warn("market depth cache read failed", slog.Any("error", err))
	} else if cached != nil {
		return Result{MarketDepth: cached}, nil
	}

	depth, err := u.orderRepo.GetMarketDepth(ctx, cmd.SecurityID)
	if err != nil {
		return Result{}, err
	}

	return Result{
		MarketDepth: depth,
	}, nil
}
