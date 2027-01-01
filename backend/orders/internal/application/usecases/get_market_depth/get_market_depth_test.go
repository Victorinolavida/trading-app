package get_market_depth

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/orders/internal/application/mocks"
	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/domain"
)

type stubCache struct {
	ports.MarketDepthCache
	depth *domain.MarketDepth
	err   error
}

func (s stubCache) GetMarketDepth(context.Context, uuid.UUID) (*domain.MarketDepth, error) {
	return s.depth, s.err
}

func TestExecuteReadsTheCacheBeforeTheDatabase(t *testing.T) {
	cached, stored := &domain.MarketDepth{}, &domain.MarketDepth{}
	for _, tc := range []struct {
		name  string
		cache stubCache
		want  *domain.MarketDepth
	}{
		{"cached", stubCache{depth: cached}, cached},
		{"not cached", stubCache{}, stored},
		{"cache unavailable", stubCache{err: errors.New("connection refused")}, stored},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, securityID := context.Background(), uuid.New()
			repo := mocks.NewMockOrderRepo()
			if tc.want == stored {
				repo.On("GetMarketDepth", ctx, securityID).Return(stored, nil).Once()
			}
			res, err := New(repo, tc.cache).Execute(ctx, Command{SecurityID: securityID})
			require.NoError(t, err)
			require.Same(t, tc.want, res.MarketDepth)
			repo.AssertExpectations(t)
		})
	}
}
