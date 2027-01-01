package postgres

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/orders/internal/domain"
)

// newTestPool applies the migrations to a throwaway schema.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run")
	}
	ctx := context.Background()
	base, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(base.Close)
	schema := "orders_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = base.Exec(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })

	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	sort.Strings(files)
	for _, file := range files {
		migration, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, strings.Split(string(migration), "-- migrate:down")[0])
		require.NoError(t, err, file)
	}
	return pool
}

func TestGetMarketDepthCountsOnlyRemainingQuantity(t *testing.T) {
	const scale = domain.Decimal(domain.DecimalScale)

	// The resting order partially trades; the other order at its price does not.
	for _, tc := range []struct{ resting, incoming string }{{"bid", "ask"}, {"ask", "bid"}} {
		t.Run(tc.resting, func(t *testing.T) {
			ctx := context.Background()
			repo := NewOrderRepository(newTestPool(t))
			securityID := uuid.New()
			newOrder := func(direction string, quantity int) *domain.Order {
				order, err := domain.NewOrder(uuid.New(), securityID, direction, "limit", quantity,
					int64(99*scale), 0, 100*scale*domain.Decimal(quantity), scale, time.Hour)
				require.NoError(t, err)
				require.NoError(t, repo.Save(ctx, order))
				return order
			}
			resting := newOrder(tc.resting, 2000)
			newOrder(tc.resting, 500)
			incoming := newOrder(tc.incoming, 200)
			_, matched := incoming.MatchWith(resting)
			require.True(t, matched)
			require.NoError(t, repo.UpdateBulk(ctx, incoming, resting))

			depth, err := repo.GetMarketDepth(ctx, securityID)
			require.NoError(t, err)
			side, opposite := depth.Bid, depth.Ask
			if tc.resting == "ask" {
				side, opposite = depth.Ask, depth.Bid
			}
			require.Empty(t, opposite)
			require.Len(t, side, 1)
			require.Equal(t, domain.Quantity(2300), side[0].AggQuantity)
			require.Equal(t, 100*scale*2300, side[0].AggNominalValue)
			require.Equal(t, int64(2), side[0].OrderCounts)
		})
	}
}
