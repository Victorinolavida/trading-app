package api

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domain"
	"github.com/victorinolavida/pkg/apperror"
	"github.com/victorinolavida/pkg/broker/memory"
)

type stubRepo struct {
	ports.NotificationRepository
	items    []*domain.Notification
	filter   ports.ListFilter
	user     uuid.UUID
	found    bool
	inserted bool
	err      error
}

func (s *stubRepo) Save(context.Context, *domain.Notification) (bool, error) {
	return s.inserted, s.err
}
func (s *stubRepo) List(_ context.Context, filter ports.ListFilter) ([]*domain.Notification, error) {
	s.filter = filter
	return s.items, s.err
}
func (s *stubRepo) MarkRead(_ context.Context, user, _ uuid.UUID) (bool, error) {
	s.user = user
	return s.found, s.err
}

func stored(user uuid.UUID) *domain.Notification {
	return domain.ReconstructNotification(uuid.New(), user, uuid.New(), "order.created", []byte(`{}`), time.Now(), nil)
}

func TestListPaginationAndIdentity(t *testing.T) {
	user := uuid.New()
	repo := &stubRepo{items: []*domain.Notification{stored(user), stored(user)}}
	m := newModule(repo, memory.NewBus())
	page, err := m.List(t.Context(), ListQuery{UserID: user.String(), Limit: 1})
	if err != nil || len(page.Notifications) != 1 || page.Next == nil || page.Next.ID != repo.items[0].ID().String() || repo.filter.UserID != user {
		t.Fatalf("unexpected result: %+v %v", page, err)
	}
	if _, err := m.List(t.Context(), ListQuery{UserID: user.String(), Cursor: page.Next}); err != nil || repo.filter.After == nil || repo.filter.After.ID != repo.items[0].ID() {
		t.Fatalf("the cursor did not reach the repository: %+v %v", repo.filter, err)
	}
	for name, query := range map[string]ListQuery{
		"user":   {UserID: "bad"},
		"limit":  {UserID: user.String(), Limit: 101},
		"cursor": {UserID: user.String(), Cursor: &Cursor{ID: "bad", CreatedAt: time.Now()}},
	} {
		if _, err := m.List(t.Context(), query); apperror.KindOf(err) != apperror.InvalidArgument {
			t.Errorf("invalid %s: %v", name, err)
		}
	}
	repo.err = errors.New("down")
	if _, err := m.List(t.Context(), ListQuery{UserID: user.String()}); apperror.KindOf(err) != apperror.Internal {
		t.Errorf("repository failure: %v", err)
	}
}

func TestMarkReadDoesNotExposeOtherUsers(t *testing.T) {
	repo, user := &stubRepo{}, uuid.New()
	err := newModule(repo, memory.NewBus()).MarkRead(t.Context(), user.String(), uuid.NewString())
	if apperror.KindOf(err) != apperror.NotFound || repo.user != user {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestReceive(t *testing.T) {
	user := uuid.New()
	key := fmt.Sprintf("notifications.private.%s.order.discarded", user)
	event := func(eventType string) string {
		return fmt.Sprintf(`{"id":%q,"type":"notifications.private.%s.%s","sequence":1,"occurred_at":"2027-01-01T00:00:00Z","payload":{"schema_version":1,"event_type":%q,"user_id":%q,"reason":"internal_crossing","order":{"id":%q,"security_id":%q}}}`,
			uuid.New(), user, eventType, eventType, user, uuid.New(), uuid.New())
	}
	valid := event("order.discarded")
	otherUser := "notifications.private." + uuid.NewString() + ".order.discarded"
	unknownKey := fmt.Sprintf("notifications.private.%s.order.unknown", user)

	for _, tc := range []struct {
		name       string
		repo       stubRepo
		key, event string
		wantErr    bool
		wantKind   apperror.Kind
		wantSignal bool
	}{
		{"new event is stored and signaled", stubRepo{inserted: true}, key, valid, false, 0, true},
		{"repeated event is not signaled again", stubRepo{}, key, valid, false, 0, false},
		{"store failure can be retried", stubRepo{err: errors.New("down")}, key, valid, true, apperror.Internal, false},
		{"malformed event is permanent", stubRepo{inserted: true}, key, `{`, true, apperror.InvalidArgument, false},
		{"another recipient's route is permanent", stubRepo{inserted: true}, otherUser, valid, true, apperror.InvalidArgument, false},
		{"unknown event type is permanent", stubRepo{inserted: true}, unknownKey, event("order.unknown"), true, apperror.InvalidArgument, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := memory.NewBus()
			subscription := bus.Subscribe(LiveTopic(user.String()), 1)
			defer subscription.Close()
			err := newModule(&tc.repo, bus).Receive(t.Context(), tc.key, []byte(tc.event))
			if (err != nil) != tc.wantErr || (err != nil && apperror.KindOf(err) != tc.wantKind) {
				t.Errorf("unexpected error: %v", err)
			}
			select {
			case body := <-subscription.Messages():
				if !tc.wantSignal || !strings.Contains(string(body), `"reason":"internal_crossing"`) {
					t.Errorf("unexpected signal: %s", body)
				}
			default:
				if tc.wantSignal {
					t.Error("no signal")
				}
			}
		})
	}
}
