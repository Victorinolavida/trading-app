package recordnotification

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/application/ports"
	"github.com/victorinolavida/notifications/internal/domain"
	"github.com/victorinolavida/notifications/internal/domainerrors"
)

type fakeRepo struct {
	ports.NotificationRepository
	created bool
	err     error
	saved   *domain.Notification
}

func (f *fakeRepo) Save(_ context.Context, n *domain.Notification) (bool, error) {
	f.saved = n
	return f.created, f.err
}

type fakeNotifier struct {
	err      error
	signaled []*domain.Notification
}

func (f *fakeNotifier) NotifyCreated(_ context.Context, n *domain.Notification) error {
	f.signaled = append(f.signaled, n)
	return f.err
}

func TestExecute(t *testing.T) {
	failure := errors.New("failure")
	valid := Command{UserID: uuid.New(), EventID: uuid.New(), EventType: "order.created", Payload: []byte(`{}`), OccurredAt: time.Now()}
	invalid := valid
	invalid.EventType = "order.unknown"
	for _, tc := range []struct {
		name     string
		cmd      Command
		repo     fakeRepo
		notifier fakeNotifier
		want     error
		signals  int
	}{
		{"new event", valid, fakeRepo{created: true}, fakeNotifier{}, nil, 1},
		{"repeated event", valid, fakeRepo{}, fakeNotifier{}, nil, 0},
		{"failed signal", valid, fakeRepo{created: true}, fakeNotifier{err: failure}, nil, 1},
		{"failed save", valid, fakeRepo{err: failure}, fakeNotifier{}, failure, 0},
		{"invalid event", invalid, fakeRepo{created: true}, fakeNotifier{}, domainerrors.ErrInvalidEventType, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := New(&tc.repo, &tc.notifier).Execute(context.Background(), tc.cmd)
			if !errors.Is(err, tc.want) || len(tc.notifier.signaled) != tc.signals {
				t.Fatalf("got %v and %d signals, want %v and %d", err, len(tc.notifier.signaled), tc.want, tc.signals)
			}
			if tc.signals > 0 && tc.notifier.signaled[0] != tc.repo.saved {
				t.Fatal("signaled a different notification than the saved one")
			}
		})
	}
}
