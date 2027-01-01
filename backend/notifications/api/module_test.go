package api

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/victorinolavida/pkg/apperror"
	"module/internal/adapters/out/postgres"
)

type stubRepo struct {
	items []postgres.Notification
	user  uuid.UUID
	found bool
}

func (s *stubRepo) List(_ context.Context, u uuid.UUID, _ bool, _ *postgres.Cursor, _ int) ([]postgres.Notification, error) {
	s.user = u
	return s.items, nil
}
func (*stubRepo) UnreadCount(context.Context, uuid.UUID) (int64, error) { return 3, nil }
func (s *stubRepo) MarkRead(_ context.Context, u uuid.UUID, _ uuid.UUID) (bool, error) {
	s.user = u
	return s.found, nil
}
func (*stubRepo) MarkAllRead(context.Context, uuid.UUID) (int64, error) { return 2, nil }

func TestListPaginationAndIdentity(t *testing.T) {
	user := uuid.New()
	now := time.Now().UTC()
	repo := &stubRepo{items: []postgres.Notification{{ID: uuid.New(), CreatedAt: now, EventType: "order.created", Payload: []byte(`{}`)}, {ID: uuid.New(), CreatedAt: now, EventType: "order.created", Payload: []byte(`{}`)}}}
	m := &Module{repo: repo}
	page, err := m.List(context.Background(), ListQuery{UserID: user.String(), Limit: 1})
	if err != nil || len(page.Notifications) != 1 || page.Next == nil || page.Next.ID != repo.items[0].ID.String() || repo.user != user {
		t.Fatalf("unexpected result: %+v %v", page, err)
	}
	if _, err := m.List(context.Background(), ListQuery{UserID: "bad"}); apperror.KindOf(err) != apperror.InvalidArgument {
		t.Fatalf("invalid user: %v", err)
	}
}

func TestMarkReadDoesNotExposeOtherUsers(t *testing.T) {
	repo := &stubRepo{}
	user := uuid.New()
	err := (&Module{repo: repo}).MarkRead(context.Background(), user.String(), uuid.NewString())
	if apperror.KindOf(err) != apperror.NotFound || repo.user != user {
		t.Fatalf("unexpected result: %v", err)
	}
}
