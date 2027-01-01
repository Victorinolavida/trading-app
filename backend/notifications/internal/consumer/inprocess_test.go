package consumer

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/victorinolavida/pkg/apperror"
	"github.com/victorinolavida/pkg/broker/memory"
	"module/internal/adapters/out/postgres"
)

type saveResult struct {
	inserted bool
	err      error
}

func (s saveResult) Save(context.Context, postgres.Notification) (bool, error) {
	return s.inserted, s.err
}

func TestInProcessReceive(t *testing.T) {
	user := uuid.New()
	key := fmt.Sprintf("notifications.private.%s.order.created", user)
	valid := fmt.Sprintf(`{"id":%q,"type":%q,"sequence":1,"occurred_at":"2027-01-01T00:00:00Z","payload":{"schema_version":1,"event_type":"order.created","user_id":%q,"order":{"id":%q,"security_id":%q}}}`,
		uuid.New(), key, user, uuid.New(), uuid.New())

	tests := []struct {
		name       string
		store      saveResult
		key, event string
		wantErr    bool
		wantKind   apperror.Kind
		wantSignal bool
	}{
		{"new event is stored and signaled", saveResult{inserted: true}, key, valid, false, 0, true},
		{"repeated event is not signaled again", saveResult{}, key, valid, false, 0, false},
		{"store failure can be retried", saveResult{err: errors.New("down")}, key, valid, true, apperror.Internal, false},
		{"malformed event is permanent", saveResult{inserted: true}, key, `{`, true, apperror.InvalidArgument, false},
		{"another recipient's route is permanent", saveResult{inserted: true}, "notifications.private." + uuid.NewString() + ".order.created", valid, true, apperror.InvalidArgument, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bus := memory.NewBus()
			subscription := bus.Subscribe(LiveTopic(user.String()), 1)
			err := NewInProcess(tt.store, bus).Receive(t.Context(), tt.key, []byte(tt.event))
			if (err != nil) != tt.wantErr || (err != nil && apperror.KindOf(err) != tt.wantKind) {
				t.Errorf("unexpected error: %v", err)
			}
			if got := len(subscription.Messages()) == 1; got != tt.wantSignal {
				t.Errorf("signal = %v, want %v", got, tt.wantSignal)
			}
		})
	}
}
