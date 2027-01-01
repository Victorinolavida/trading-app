package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/application/usecases/cancel_order"
	"github.com/victorinolavida/orders/internal/domain"
	"github.com/victorinolavida/orders/internal/domainerrors"
)

// fillBeforeLock commits a competing change just before the lock is acquired.
type fillBeforeLock struct {
	ports.TxManager
	fill func()
}

func (m fillBeforeLock) Lock(ctx context.Context, securityID string) error {
	m.fill()
	return m.TxManager.Lock(ctx, securityID)
}

type counter struct{ n int64 }

func (c *counter) Incr(context.Context, string) (int64, error) {
	c.n++
	return c.n, nil
}

func TestCancelOrderKeepsFillsCommittedBeforeTheLock(t *testing.T) {
	const scale = domain.Decimal(domain.DecimalScale)

	for _, tc := range []struct {
		name       string
		filled     int
		wantErr    error
		wantStatus domain.OrderStatus
	}{
		{"partial fill", 200, nil, domain.OrderStatusCancelled},
		{"complete fill", 2000, domainerrors.ErrOrderNotActive, domain.OrderStatusFullyAllocated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool := newTestPool(t)
			repo := NewOrderRepository(pool)
			securityID := uuid.New()
			newOrder := func(direction string, quantity int) *domain.Order {
				order, err := domain.NewOrder(uuid.New(), securityID, direction, "limit", quantity,
					int64(99*scale), 0, 100*scale*domain.Decimal(quantity), scale, time.Hour)
				require.NoError(t, err)
				require.NoError(t, repo.Save(ctx, order))
				return order
			}
			resting, incoming := newOrder("bid", 2000), newOrder("ask", tc.filled)
			tx := fillBeforeLock{NewTxManager(pool), func() {
				_, matched := incoming.MatchWith(resting)
				require.True(t, matched)
				require.NoError(t, repo.UpdateBulk(ctx, incoming, resting))
			}}

			usecase := cancel_order.New(repo, nil, tx, NewNotificationOutbox(&counter{}))
			_, err := usecase.Execute(ctx, cancel_order.Command{OrderID: resting.PublicID(), TraderID: resting.TraderID()})
			require.ErrorIs(t, err, tc.wantErr)

			saved, err := repo.GetByID(ctx, resting.ID())
			require.NoError(t, err)
			require.Equal(t, tc.wantStatus, saved.Status())
			require.Equal(t, domain.Quantity(tc.filled), saved.AllocationQty())
		})
	}
}
