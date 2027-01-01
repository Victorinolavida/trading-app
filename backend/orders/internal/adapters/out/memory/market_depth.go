package memory

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/domain"
)

// Orders expire by the end of the day, so older levels are not worth keeping.
const marketDepthTTL = 24 * time.Hour

type savedDepth struct {
	event      domain.MarketDepthEvent
	occurredAt time.Time
	expiresAt  time.Time
}

// MarketDepthCache holds the latest published levels, one entry per security.
type MarketDepthCache struct {
	mu     sync.RWMutex
	depths map[string]savedDepth
}

var _ ports.MarketDepthCache = (*MarketDepthCache)(nil)

func NewMarketDepthCache() *MarketDepthCache {
	return &MarketDepthCache{depths: make(map[string]savedDepth)}
}

// SaveMarketDepth keeps the event, which the caller must not modify afterwards.
func (m *MarketDepthCache) SaveMarketDepth(_ context.Context, event *domain.MarketDepthEvent, occurredAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if saved, ok := m.depths[event.SecurityID]; ok && saved.occurredAt.After(occurredAt) {
		return nil
	}
	m.depths[event.SecurityID] = savedDepth{event: *event, occurredAt: occurredAt, expiresAt: time.Now().Add(marketDepthTTL)}
	return nil
}

func (m *MarketDepthCache) GetMarketDepth(_ context.Context, securityID uuid.UUID) (*domain.MarketDepth, error) {
	m.mu.RLock()
	saved, ok := m.depths[securityID.String()]
	m.mu.RUnlock()
	if !ok || time.Now().After(saved.expiresAt) {
		return nil, nil
	}
	// Builds new levels on every call, so callers cannot change the saved ones.
	return saved.event.MarketDepth()
}
