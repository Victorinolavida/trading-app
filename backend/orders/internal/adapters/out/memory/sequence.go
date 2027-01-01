// Package memory keeps in process the state that the separate orders services
// share through Redis.
package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/victorinolavida/orders/internal/application/ports"
)

// Sequences counts the events of each key.
type Sequences struct {
	mu   sync.Mutex
	last map[string]int64
}

var _ ports.MemoryPort = (*Sequences)(nil)

// LoadSequences continues from the events already saved in the outbox, so that
// numbers do not go back when the process restarts.
func LoadSequences(ctx context.Context, pool *pgxpool.Pool) (*Sequences, error) {
	rows, err := pool.Query(ctx, `SELECT routing_key, max(sequence) FROM market_depth_outbox GROUP BY routing_key`)
	if err != nil {
		return nil, fmt.Errorf("load market depth sequences: %w", err)
	}
	defer rows.Close()
	s := &Sequences{last: make(map[string]int64)}
	for rows.Next() {
		var key string
		var sequence int64
		if err := rows.Scan(&key, &sequence); err != nil {
			return nil, fmt.Errorf("load market depth sequences: %w", err)
		}
		s.last[key] = sequence
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load market depth sequences: %w", err)
	}
	return s, nil
}

func (s *Sequences) Incr(_ context.Context, key string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last[key]++
	return s.last[key], nil
}
