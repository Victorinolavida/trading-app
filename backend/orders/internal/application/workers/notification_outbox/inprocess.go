package notificationoutbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/domain"
	"github.com/victorinolavida/pkg/apperror"
)

const (
	relayInterval     = 2 * time.Second
	notificationTable = "notification_outbox"
	marketDepthTable  = "market_depth_outbox"
)

// NotificationReceiver stores a notification event. It must accept the same
// event twice, and return an InvalidArgument error for one it can never store.
type NotificationReceiver interface {
	Receive(ctx context.Context, routingKey string, event []byte) error
}

// DepthPublisher sends an order book update to the clients watching it.
type DepthPublisher interface {
	Publish(topic string, body []byte)
}

// InProcess delivers the outbox to other modules of the same process. It is the
// counterpart of Worker, which delivers it through RabbitMQ.
type InProcess struct {
	pool          *pgxpool.Pool
	notifications NotificationReceiver
	live          DepthPublisher
	depths        ports.MarketDepthCache
}

func NewInProcess(pool *pgxpool.Pool, notifications NotificationReceiver, live DepthPublisher, depths ports.MarketDepthCache) *InProcess {
	return &InProcess{pool: pool, notifications: notifications, live: live, depths: depths}
}

type outboxEvent struct {
	id       uuid.UUID
	sequence int64
	key      string
	occurred time.Time
	payload  []byte
}

// Run delivers pending events until ctx is cancelled. Failed events stay in the
// outbox and are retried, and a failure in one table does not delay the other.
func (w *InProcess) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := w.drain(ctx, notificationTable, w.deliverNotification); err != nil && ctx.Err() == nil {
			slog.Error("notification outbox delivery failed", slog.Any("error", err))
		}
		if err := w.drain(ctx, marketDepthTable, w.deliverMarketDepth); err != nil && ctx.Err() == nil {
			slog.Error("market depth outbox delivery failed", slog.Any("error", err))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(relayInterval):
		}
	}
}

type deliverFunc func(ctx context.Context, event outboxEvent, body []byte) error

func (w *InProcess) drain(ctx context.Context, table string, deliver deliverFunc) error {
	for {
		found, err := w.deliverOne(ctx, table, deliver)
		if err != nil || !found {
			return err
		}
	}
}

// deliverOne marks an event as published only after its delivery, so a crash in
// between repeats the delivery instead of losing it.
func (w *InProcess) deliverOne(ctx context.Context, table string, deliver deliverFunc) (bool, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var e outboxEvent
	err = tx.QueryRow(ctx, `SELECT id, sequence, routing_key, occurred_at, payload FROM `+table+` WHERE published_at IS NULL ORDER BY occurred_at, id FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&e.id, &e.sequence, &e.key, &e.occurred, &e.payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	body, err := marshalEvent(e.id, e.key, e.sequence, e.occurred, e.payload)
	if err != nil {
		return false, err
	}
	if err := deliver(ctx, e, body); err != nil {
		if apperror.KindOf(err) != apperror.InvalidArgument {
			return false, fmt.Errorf("deliver event %s: %w", e.id, err)
		}
		// Retrying cannot help, and would block every later event. The row stays
		// in the outbox table for inspection.
		slog.Error("skipping invalid outbox event", slog.String("table", table), slog.String("event_id", e.id.String()), slog.Any("error", err))
	}
	if _, err := tx.Exec(ctx, `UPDATE `+table+` SET published_at = now() WHERE id = $1`, e.id); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (w *InProcess) deliverNotification(ctx context.Context, e outboxEvent, body []byte) error {
	return w.notifications.Receive(ctx, e.key, body)
}

func (w *InProcess) deliverMarketDepth(ctx context.Context, e outboxEvent, body []byte) error {
	var event domain.MarketDepthEvent
	if err := json.Unmarshal(e.payload, &event); err != nil {
		return apperror.Wrap(apperror.InvalidArgument, "unmarshal market depth", err)
	}
	// Cache before publishing: a client that subscribes and then reads the cache
	// gets every update either in the snapshot or from its subscription.
	if err := w.depths.SaveMarketDepth(ctx, &event, e.occurred); err != nil {
		return fmt.Errorf("cache market depth: %w", err)
	}
	w.live.Publish(e.key, body)
	return nil
}
