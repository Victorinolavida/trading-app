package postgres

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domain"
)

func TestRepositoryIntegration(t *testing.T) {
	if os.Getenv("NOTIFICATION_INTEGRATION") != "1" {
		t.Skip("set NOTIFICATION_INTEGRATION=1 to run")
	}
	ctx := context.Background()
	url := "postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable"
	base, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	schema := "notification_repo_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := base.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = base.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") }()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	migration, err := os.ReadFile("migrations/20261121000000_create_notifications.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, strings.Split(string(migration), "-- migrate:down")[0]); err != nil {
		t.Fatal(err)
	}
	r := NewNotificationRepository(pool)
	user, other := uuid.New(), uuid.New()
	eventID, occurred := uuid.New(), time.Now().UTC()
	save := func(event uuid.UUID, at time.Time) bool {
		t.Helper()
		n, err := domain.NewNotification(user, event, "order.created", []byte(`{"event_type":"order.created"}`), at)
		if err != nil {
			t.Fatal(err)
		}
		inserted, err := r.Save(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		return inserted
	}
	list := func(filter ports.ListFilter) []*domain.Notification {
		t.Helper()
		filter.UserID, filter.Limit = user, 10
		items, err := r.List(ctx, filter)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	if !save(eventID, occurred) || save(eventID, occurred) {
		t.Fatal("an event must be stored exactly once")
	}
	items := list(ports.ListFilter{UnreadOnly: true})
	if len(items) != 1 || items[0].EventID() != eventID || items[0].EventType() != domain.OrderCreated || items[0].ReadAt() != nil {
		t.Fatalf("list %+v", items)
	}
	id := items[0].ID()

	// Same time: the id breaks the tie, so no row is skipped or repeated.
	save(uuid.New(), occurred)
	save(uuid.New(), occurred.Add(-time.Hour))
	all := list(ports.ListFilter{})
	if len(all) != 3 {
		t.Fatalf("got %d notifications, want 3", len(all))
	}
	for i, n := range all {
		rest := list(ports.ListFilter{After: &ports.Cursor{ID: n.ID(), CreatedAt: n.CreatedAt()}})
		if len(rest) != len(all)-i-1 || (len(rest) > 0 && rest[0].ID() != all[i+1].ID()) {
			t.Fatalf("wrong page after row %d: %d rows", i, len(rest))
		}
	}

	if found, err := r.MarkRead(ctx, other, id); err != nil || found {
		t.Fatalf("other user marked read: %v %v", found, err)
	}
	if count, err := r.CountUnread(ctx, user); err != nil || count != 3 {
		t.Fatalf("count %d: %v", count, err)
	}
	readAt := func() time.Time {
		t.Helper()
		if found, err := r.MarkRead(ctx, user, id); err != nil || !found {
			t.Fatalf("mark read %v: %v", found, err)
		}
		for _, n := range list(ports.ListFilter{}) {
			if n.ID() == id && n.ReadAt() != nil {
				return *n.ReadAt()
			}
		}
		t.Fatal("notification is still unread")
		return time.Time{}
	}
	if first := readAt(); !readAt().Equal(first) {
		t.Fatal("read time changed")
	}
	if items := list(ports.ListFilter{UnreadOnly: true}); len(items) != 2 {
		t.Fatalf("got %d unread, want 2", len(items))
	}
	if updated, err := r.MarkAllRead(ctx, user); err != nil || updated != 2 {
		t.Fatalf("updated %d: %v", updated, err)
	}
	if count, err := r.CountUnread(ctx, user); err != nil || count != 0 {
		t.Fatalf("count %d: %v", count, err)
	}
}
