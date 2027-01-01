package redis

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/orders/internal/domain"
	"github.com/victorinolavida/pkg/redis"
)

func TestMarketDepthCache(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run")
	}
	ctx := context.Background()
	rdb := goredis.NewClient(&goredis.Options{Addr: addr})
	defer rdb.Close()
	cache := NewMarketDepthCache(&redis.Client{Rdb: rdb})
	securityID := uuid.New()
	defer rdb.Del(ctx, marketDepthKey(securityID.String()))

	depth, err := cache.GetMarketDepth(ctx, securityID)
	require.NoError(t, err)
	require.Nil(t, depth)

	withQuantity := func(quantity domain.Quantity) *domain.MarketDepth {
		return &domain.MarketDepth{
			Ask: []*domain.MarketDepthSide{},
			Bid: []*domain.MarketDepthSide{
				domain.ReconstructMarketDepth(99_123_456, 180_000_500_000, quantity, domain.DirectionBid, 2),
			},
		}
	}
	now := time.Now()
	save := func(quantity domain.Quantity, at time.Time) {
		require.NoError(t, cache.SaveMarketDepth(ctx, domain.NewMarketDepthEvent(securityID.String(), withQuantity(quantity)), at))
	}
	requireQuantity := func(quantity domain.Quantity) {
		t.Helper()
		depth, err := cache.GetMarketDepth(ctx, securityID)
		require.NoError(t, err)
		require.Equal(t, withQuantity(quantity), depth)
	}

	save(2000, now)
	requireQuantity(2000)
	save(1800, now.Add(time.Microsecond))
	requireQuantity(1800)
	save(2000, now)
	requireQuantity(1800) // a late, older event must not win

	ttl, err := rdb.PTTL(ctx, marketDepthKey(securityID.String())).Result()
	require.NoError(t, err)
	require.Positive(t, ttl)
}
