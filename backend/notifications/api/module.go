// Package api is the public boundary of the notifications bounded context.
package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/victorinolavida/pkg/apperror"
	"github.com/victorinolavida/pkg/broker/memory"
	"module/internal/adapters/out/postgres"
	"module/internal/consumer"
)

// Schema is the Postgres schema owned by this module.
const Schema = "notifications"

const (
	defaultLimit = 50
	maxLimit     = 100
)

// Notification is the representation exposed across module boundaries.
type Notification struct {
	ID        string
	EventType string
	Payload   json.RawMessage
	CreatedAt time.Time
	ReadAt    *time.Time
}

// Cursor points at the last notification of a page.
type Cursor struct {
	ID        string
	CreatedAt time.Time
}

// ListQuery selects a page of a user's notifications. Limit defaults to 50.
type ListQuery struct {
	UserID     string
	UnreadOnly bool
	Limit      int
	Cursor     *Cursor
}

// Page is one page of notifications. Next is nil on the last page.
type Page struct {
	Notifications []Notification
	Next          *Cursor
}

type repository interface {
	List(context.Context, uuid.UUID, bool, *postgres.Cursor, int) ([]postgres.Notification, error)
	UnreadCount(context.Context, uuid.UUID) (int64, error)
	MarkRead(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	MarkAllRead(context.Context, uuid.UUID) (int64, error)
}

// Deps are the resources the module needs. The caller owns and closes them.
type Deps struct {
	Pool *pgxpool.Pool
	Live *memory.Bus
}

// Module is the in-process notifications module.
type Module struct {
	repo     repository
	consumer *consumer.InProcess
}

// New wires the notifications module on top of a pool bound to its schema.
func New(deps Deps) *Module {
	repo := postgres.New(deps.Pool)
	return &Module{repo: repo, consumer: consumer.NewInProcess(repo, deps.Live)}
}

// LiveTopic is the bus topic that signals changes in a user's notifications.
func LiveTopic(userID string) string { return consumer.LiveTopic(userID) }

// Receive stores an event published by the orders module. It is safe to call
// again with the same event; an InvalidArgument error must not be retried.
func (m *Module) Receive(ctx context.Context, routingKey string, event []byte) error {
	return m.consumer.Receive(ctx, routingKey, event)
}

// List returns a page of the user's notifications, newest first.
func (m *Module) List(ctx context.Context, query ListQuery) (Page, error) {
	user, err := parseUserID(query.UserID)
	if err != nil {
		return Page{}, err
	}
	limit := query.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	if limit < 1 || limit > maxLimit {
		return Page{}, apperror.New(apperror.InvalidArgument, "limit must be between 1 and 100")
	}
	var cursor *postgres.Cursor
	if query.Cursor != nil {
		id, err := uuid.Parse(query.Cursor.ID)
		if err != nil || id == uuid.Nil || query.Cursor.CreatedAt.IsZero() {
			return Page{}, apperror.New(apperror.InvalidArgument, "invalid cursor")
		}
		cursor = &postgres.Cursor{ID: id, CreatedAt: query.Cursor.CreatedAt}
	}

	// One extra row tells whether there is another page.
	items, err := m.repo.List(ctx, user, query.UnreadOnly, cursor, limit+1)
	if err != nil {
		return Page{}, apperror.Wrap(apperror.Internal, "failed to list notifications", err)
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	page := Page{Notifications: make([]Notification, 0, len(items))}
	for _, n := range items {
		item := Notification{ID: n.ID.String(), EventType: n.EventType, Payload: n.Payload, CreatedAt: n.CreatedAt.UTC()}
		if n.ReadAt != nil {
			readAt := n.ReadAt.UTC()
			item.ReadAt = &readAt
		}
		page.Notifications = append(page.Notifications, item)
	}
	if more {
		last := page.Notifications[len(page.Notifications)-1]
		page.Next = &Cursor{ID: last.ID, CreatedAt: last.CreatedAt}
	}
	return page, nil
}

// UnreadCount returns how many notifications the user has not read.
func (m *Module) UnreadCount(ctx context.Context, userID string) (int64, error) {
	user, err := parseUserID(userID)
	if err != nil {
		return 0, err
	}
	count, err := m.repo.UnreadCount(ctx, user)
	if err != nil {
		return 0, apperror.Wrap(apperror.Internal, "failed to count notifications", err)
	}
	return count, nil
}

// MarkRead marks one of the user's notifications as read.
func (m *Module) MarkRead(ctx context.Context, userID, notificationID string) error {
	user, err := parseUserID(userID)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(notificationID)
	if err != nil || id == uuid.Nil {
		return apperror.New(apperror.InvalidArgument, "invalid notification id")
	}
	found, err := m.repo.MarkRead(ctx, user, id)
	if err != nil {
		return apperror.Wrap(apperror.Internal, "failed to mark notification read", err)
	}
	if !found {
		return apperror.New(apperror.NotFound, "notification not found")
	}
	return nil
}

// MarkAllRead marks every notification of the user as read.
func (m *Module) MarkAllRead(ctx context.Context, userID string) error {
	user, err := parseUserID(userID)
	if err != nil {
		return err
	}
	if _, err := m.repo.MarkAllRead(ctx, user); err != nil {
		return apperror.Wrap(apperror.Internal, "failed to mark notifications read", err)
	}
	return nil
}

func parseUserID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, apperror.New(apperror.InvalidArgument, "invalid user id")
	}
	return id, nil
}
