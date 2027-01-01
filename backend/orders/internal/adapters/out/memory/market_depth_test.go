package memory

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/orders/internal/domain"
)

func bidEvent(id uuid.UUID, price string) *domain.MarketDepthEvent {
	return &domain.MarketDepthEvent{SecurityID: id.String(), Bid: []*domain.MarketDepthSideEvent{
		{Price: price, AggNominalValue: "100", AggQuantity: 1, OrderCounts: 1, Direction: "bid"},
	}}
}

func TestMarketDepthCacheIgnoresOlderEvents(t *testing.T) {
	c, id, now := NewMarketDepthCache(), uuid.New(), time.Now()

	depth, err := c.GetMarketDepth(t.Context(), id)
	require.NoError(t, err)
	require.Nil(t, depth, "nothing saved yet")

	require.NoError(t, c.SaveMarketDepth(t.Context(), bidEvent(id, "99"), now))
	require.NoError(t, c.SaveMarketDepth(t.Context(), bidEvent(id, "98"), now.Add(-time.Second)))
	depth, err = c.GetMarketDepth(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, "99", depth.Bid[0].Price.String())

	require.NoError(t, c.SaveMarketDepth(t.Context(), bidEvent(id, "97"), now.Add(time.Second)))
	depth, err = c.GetMarketDepth(t.Context(), id)
	require.NoError(t, err)
	require.Equal(t, "97", depth.Bid[0].Price.String())
}

func TestMarketDepthCacheExpires(t *testing.T) {
	c, id := NewMarketDepthCache(), uuid.New()
	require.NoError(t, c.SaveMarketDepth(t.Context(), bidEvent(id, "99"), time.Now()))
	saved := c.depths[id.String()]
	saved.expiresAt = time.Now().Add(-time.Second)
	c.depths[id.String()] = saved

	depth, err := c.GetMarketDepth(t.Context(), id)
	require.NoError(t, err)
	require.Nil(t, depth)
}
