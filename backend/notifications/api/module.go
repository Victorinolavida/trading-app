// Package api is the public boundary of the notifications bounded context.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	rabbitmqin "github.com/victorinolavida/notifications/internal/adapters/in/rabbitmq"
	"github.com/victorinolavida/notifications/internal/adapters/out/postgres"
	rabbitmqout "github.com/victorinolavida/notifications/internal/adapters/out/rabbitmq"
	"github.com/victorinolavida/notifications/internal/application/ports"
	countunread "github.com/victorinolavida/notifications/internal/application/usecases/count_unread"
	listnotifications "github.com/victorinolavida/notifications/internal/application/usecases/list_notifications"
	markallread "github.com/victorinolavida/notifications/internal/application/usecases/mark_all_read"
	markread "github.com/victorinolavida/notifications/internal/application/usecases/mark_read"
	recordnotification "github.com/victorinolavida/notifications/internal/application/usecases/record_notification"
	"github.com/victorinolavida/notifications/internal/domainerrors"
	"github.com/victorinolavida/pkg/apperror"
	"github.com/victorinolavida/pkg/broker/memory"
)

// Schema is the Postgres schema owned by this module.
const Schema = "notifications"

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

// Deps are the resources the module needs. The caller owns and closes them.
type Deps struct {
	Pool *pgxpool.Pool
	Live *memory.Bus
}

// Module is the in-process notifications module.
type Module struct {
	receiver    *rabbitmqin.InProcessReceiver
	list        *listnotifications.Usecase
	countUnread *countunread.Usecase
	markRead    *markread.Usecase
	markAllRead *markallread.Usecase
}

// New wires the notifications module on top of a pool bound to its schema.
func New(deps Deps) *Module {
	return newModule(postgres.NewNotificationRepository(deps.Pool), deps.Live)
}

func newModule(repo ports.NotificationRepository, live *memory.Bus) *Module {
	record := recordnotification.New(repo, rabbitmqout.NewInProcessLiveNotifier(live))
	return &Module{
		receiver:    rabbitmqin.NewInProcessReceiver(record),
		list:        listnotifications.New(repo),
		countUnread: countunread.New(repo),
		markRead:    markread.New(repo),
		markAllRead: markallread.New(repo),
	}
}

// LiveTopic is the bus topic that signals changes in a user's notifications.
func LiveTopic(userID string) string { return rabbitmqout.LiveTopic(userID) }

// Receive stores an event published by the orders module. It is safe to call
// again with the same event; an InvalidArgument error must not be retried.
func (m *Module) Receive(ctx context.Context, routingKey string, event []byte) error {
	return m.receiver.Receive(ctx, routingKey, event)
}

// List returns a page of the user's notifications, newest first.
func (m *Module) List(ctx context.Context, query ListQuery) (Page, error) {
	cmd := listnotifications.Command{UserID: parseID(query.UserID), UnreadOnly: query.UnreadOnly, Limit: query.Limit}
	if c := query.Cursor; c != nil {
		cmd.After = &ports.Cursor{ID: parseID(c.ID), CreatedAt: c.CreatedAt}
	}
	result, err := m.list.Execute(ctx, cmd)
	if err != nil {
		return Page{}, mapError(err)
	}
	page := Page{Notifications: make([]Notification, 0, len(result.Notifications))}
	for _, n := range result.Notifications {
		item := Notification{ID: n.ID.String(), EventType: n.EventType, Payload: n.Payload, CreatedAt: n.CreatedAt.UTC()}
		if n.ReadAt != nil {
			readAt := n.ReadAt.UTC()
			item.ReadAt = &readAt
		}
		page.Notifications = append(page.Notifications, item)
	}
	if next := result.Next; next != nil {
		page.Next = &Cursor{ID: next.ID.String(), CreatedAt: next.CreatedAt.UTC()}
	}
	return page, nil
}

// UnreadCount returns how many notifications the user has not read.
func (m *Module) UnreadCount(ctx context.Context, userID string) (int64, error) {
	count, err := m.countUnread.Execute(ctx, parseID(userID))
	if err != nil {
		return 0, mapError(err)
	}
	return count, nil
}

// MarkRead marks one of the user's notifications as read.
func (m *Module) MarkRead(ctx context.Context, userID, notificationID string) error {
	err := m.markRead.Execute(ctx, markread.Command{UserID: parseID(userID), NotificationID: parseID(notificationID)})
	if err != nil {
		return mapError(err)
	}
	return nil
}

// MarkAllRead marks every notification of the user as read.
func (m *Module) MarkAllRead(ctx context.Context, userID string) error {
	if _, err := m.markAllRead.Execute(ctx, parseID(userID)); err != nil {
		return mapError(err)
	}
	return nil
}

// parseID returns the nil id for malformed values: the use cases reject it with
// the error of the field it belongs to.
func parseID(value string) uuid.UUID {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil
	}
	return id
}

func mapError(err error) error {
	switch {
	case domainerrors.IsValidation(err):
		return apperror.Wrap(apperror.InvalidArgument, err.Error(), err)
	case errors.Is(err, domainerrors.ErrNotificationNotFound):
		return apperror.Wrap(apperror.NotFound, err.Error(), err)
	default:
		return apperror.Wrap(apperror.Internal, "notifications request failed", err)
	}
}
