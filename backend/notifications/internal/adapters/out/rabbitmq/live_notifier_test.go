package rabbitmq

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/domain"
)

func TestLiveSignalCarriesDiscardReason(t *testing.T) {
	for _, tc := range []struct{ name, eventType, payload, want string }{
		{"discarded", "order.discarded", `{"reason":"internal_crossing"}`, `,"event_type":"order.discarded","reason":"internal_crossing"}`},
		{"no reason", "order.created", `{}`, `,"event_type":"order.created"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, err := domain.NewNotification(uuid.New(), uuid.New(), tc.eventType, []byte(tc.payload), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			want := `{"id":"` + n.ID().String() + `"` + tc.want
			if got, err := liveSignal(n); err != nil || string(got) != want {
				t.Fatalf("got %s (%v), want %s", got, err, want)
			}
		})
	}
}
