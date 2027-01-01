package notificationoutbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	memoryadapter "github.com/victorinolavida/orders/internal/adapters/out/memory"
	"github.com/victorinolavida/pkg/apperror"
	"github.com/victorinolavida/pkg/broker/memory"
)

// receiver fails with the queued errors first, then accepts every event.
type receiver struct {
	errs     []error
	received []string
}

func (r *receiver) Receive(_ context.Context, key string, _ []byte) error {
	if len(r.errs) > 0 {
		err := r.errs[0]
		r.errs = r.errs[1:]
		return err
	}
	r.received = append(r.received, key)
	return nil
}

func outboxPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("NOTIFICATION_INTEGRATION") != "1" {
		t.Skip("set NOTIFICATION_INTEGRATION=1 to run")
	}
	const url = "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable"
	base, err := pgxpool.New(t.Context(), url)
	require.NoError(t, err)
	t.Cleanup(base.Close)
	schema := "inprocess_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = base.Exec(t.Context(), "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	cfg, err := pgxpool.ParseConfig(url)
	require.NoError(t, err)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	for _, file := range []string{"20261121000000_notification_outbox.sql", "20261121000001_market_depth_outbox.sql"} {
		migration, err := os.ReadFile("../../../adapters/out/postgres/migrations/" + file)
		require.NoError(t, err)
		_, err = pool.Exec(t.Context(), strings.Split(string(migration), "-- migrate:down")[0])
		require.NoError(t, err)
	}
	return pool
}

func addNotification(t *testing.T, pool *pgxpool.Pool, key string, at time.Time) {
	t.Helper()
	_, err := pool.Exec(t.Context(), `INSERT INTO notification_outbox (id, user_id, sequence, routing_key, occurred_at, payload) VALUES ($1,$2,1,$3,$4,'{}')`, uuid.New(), uuid.New(), key, at)
	require.NoError(t, err)
}

func addDepth(t *testing.T, pool *pgxpool.Pool, securityID uuid.UUID, sequence int64) {
	t.Helper()
	payload := `{"security_id":"` + securityID.String() + `","ask":null,"bid":[{"price":"99","nominal_value":"100","quantity":1,"order_counts":1,"direction":"bid"}]}`
	_, err := pool.Exec(t.Context(), `INSERT INTO market_depth_outbox (id, sequence, routing_key, occurred_at, payload) VALUES ($1,$2,$3,now(),$4)`, uuid.New(), sequence, "market.depth."+securityID.String(), payload)
	require.NoError(t, err)
}

func pending(t *testing.T, pool *pgxpool.Pool, table string) (n int) {
	t.Helper()
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT count(*) FROM `+table+` WHERE published_at IS NULL`).Scan(&n))
	return n
}

func TestInProcessKeepsFailedEventsAndSkipsInvalidOnes(t *testing.T) {
	pool := outboxPool(t)
	now := time.Now()
	addNotification(t, pool, "first", now)
	addNotification(t, pool, "second", now.Add(time.Second))
	r := &receiver{errs: []error{errors.New("database unavailable"), apperror.New(apperror.InvalidArgument, "bad event")}}
	w := NewInProcess(pool, r, memory.NewBus(), memoryadapter.NewMarketDepthCache())

	require.ErrorContains(t, w.drain(t.Context(), notificationTable, w.deliverNotification), "database unavailable")
	require.Equal(t, 2, pending(t, pool, notificationTable), "a failed event must stay pending")

	require.NoError(t, w.drain(t.Context(), notificationTable, w.deliverNotification))
	require.Equal(t, []string{"second"}, r.received, "an invalid event must not block the next one")
	require.Zero(t, pending(t, pool, notificationTable))
}

func TestInProcessPublishesAndCachesMarketDepth(t *testing.T) {
	pool := outboxPool(t)
	securityID := uuid.New()
	addDepth(t, pool, securityID, 7)
	bus, cache := memory.NewBus(), memoryadapter.NewMarketDepthCache()
	subscription := bus.Subscribe("market.depth."+securityID.String(), 1)
	defer subscription.Close()

	// A failing receiver must not hold back the order book.
	addNotification(t, pool, "stuck", time.Now())
	failing := &receiver{errs: []error{errors.New("down"), errors.New("down"), errors.New("down")}}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		NewInProcess(pool, failing, bus, cache).Run(ctx)
	}()
	var body []byte
	select {
	case body = <-subscription.Messages():
	case <-time.After(5 * time.Second):
	}
	cancel()
	<-done

	var event struct{ Sequence int64 }
	require.NoError(t, json.Unmarshal(body, &event))
	require.Equal(t, int64(7), event.Sequence)
	depth, err := cache.GetMarketDepth(t.Context(), securityID)
	require.NoError(t, err)
	require.Equal(t, "99", depth.Bid[0].Price.String())
}

func TestSequencesContinueAfterARestart(t *testing.T) {
	pool := outboxPool(t)
	securityID := uuid.New()
	addDepth(t, pool, securityID, 3)
	addDepth(t, pool, securityID, 9)

	sequences, err := memoryadapter.LoadSequences(t.Context(), pool)
	require.NoError(t, err)
	next, err := sequences.Incr(t.Context(), "market.depth."+securityID.String())
	require.NoError(t, err)
	require.Equal(t, int64(10), next)
	first, err := sequences.Incr(t.Context(), "market.depth.other")
	require.NoError(t, err)
	require.Equal(t, int64(1), first)
}
