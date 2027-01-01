package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/victorinolavida/notifications/internal/adapters/out/postgres/sqlc"
	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domain"
)

type NotificationRepository struct {
	queries *sqlc.Queries
}

func NewNotificationRepository(pool *pgxpool.Pool) *NotificationRepository {
	return &NotificationRepository{queries: sqlc.New(pool)}
}

var _ ports.NotificationRepository = (*NotificationRepository)(nil)

func (r *NotificationRepository) Save(ctx context.Context, n *domain.Notification) (bool, error) {
	rows, err := r.queries.SaveNotification(ctx, sqlc.SaveNotificationParams{
		ID:        n.ID(),
		UserID:    n.UserID(),
		EventID:   n.EventID(),
		EventType: n.EventType().String(),
		Payload:   n.Payload(),
		CreatedAt: pgtype.Timestamptz{Time: n.CreatedAt(), Valid: true},
	})
	return rows == 1, err
}

func (r *NotificationRepository) List(ctx context.Context, filter ports.ListFilter) ([]*domain.Notification, error) {
	params := sqlc.ListNotificationsParams{
		UserID:     filter.UserID,
		UnreadOnly: filter.UnreadOnly,
		MaxRows:    int32(filter.Limit),
	}
	if after := filter.After; after != nil {
		params.AfterCreatedAt = pgtype.Timestamptz{Time: after.CreatedAt, Valid: true}
		params.AfterID = pgtype.UUID{Bytes: after.ID, Valid: true}
	}
	rows, err := r.queries.ListNotifications(ctx, params)
	if err != nil {
		return nil, err
	}
	result := make([]*domain.Notification, 0, len(rows))
	for _, row := range rows {
		result = append(result, toDomain(row))
	}
	return result, nil
}

func (r *NotificationRepository) CountUnread(ctx context.Context, userID uuid.UUID) (int64, error) {
	return r.queries.CountUnread(ctx, userID)
}

func (r *NotificationRepository) MarkRead(ctx context.Context, userID, id uuid.UUID) (bool, error) {
	rows, err := r.queries.MarkRead(ctx, sqlc.MarkReadParams{UserID: userID, ID: id})
	return rows == 1, err
}

func (r *NotificationRepository) MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error) {
	return r.queries.MarkAllRead(ctx, userID)
}

func toDomain(row sqlc.Notification) *domain.Notification {
	var readAt *time.Time
	if row.ReadAt.Valid {
		readAt = &row.ReadAt.Time
	}
	return domain.ReconstructNotification(row.ID, row.UserID, row.EventID, row.EventType, row.Payload, row.CreatedAt.Time, readAt)
}
