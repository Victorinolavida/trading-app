package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/domain"
	"github.com/victorinolavida/pkg/redis"
)

// Orders expire by the end of the day, so older levels are not worth keeping.
const marketDepthTTL = 24 * time.Hour

// saveMarketDepth replaces the saved levels unless they are newer. It compares
// event times because the sequence counter restarts if Redis loses its data.
var saveMarketDepth = goredis.NewScript(`
local saved = redis.call('HGET', KEYS[1], 'occurred_at')
if saved and tonumber(saved) > tonumber(ARGV[1]) then
	return 0
end
redis.call('HSET', KEYS[1], 'occurred_at', ARGV[1], 'payload', ARGV[2])
redis.call('PEXPIRE', KEYS[1], ARGV[3])
return 1
`)

type MarketDepthCache struct {
	c *redis.Client
}

var _ ports.MarketDepthCache = (*MarketDepthCache)(nil)

func NewMarketDepthCache(c *redis.Client) *MarketDepthCache {
	return &MarketDepthCache{c: c}
}

// marketDepthKey differs from the event type, which is the sequence counter key.
func marketDepthKey(securityID string) string {
	return "market.depth.snapshot." + securityID
}

func (m *MarketDepthCache) SaveMarketDepth(ctx context.Context, event *domain.MarketDepthEvent, occurredAt time.Time) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal market depth: %w", err)
	}
	return saveMarketDepth.Run(ctx, m.c.Rdb, []string{marketDepthKey(event.SecurityID)},
		occurredAt.UnixMicro(), payload, marketDepthTTL.Milliseconds()).Err()
}

func (m *MarketDepthCache) GetMarketDepth(ctx context.Context, securityID uuid.UUID) (*domain.MarketDepth, error) {
	payload, err := m.c.Rdb.HGet(ctx, marketDepthKey(securityID.String()), "payload").Bytes()
	if errors.Is(err, goredis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var event domain.MarketDepthEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("unmarshal market depth: %w", err)
	}
	return event.MarketDepth()
}
