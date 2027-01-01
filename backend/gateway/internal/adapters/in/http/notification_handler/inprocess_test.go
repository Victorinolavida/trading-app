package notificationhandler

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/gateway/config"
	"github.com/victorinolavida/pkg/broker/memory"
	cfg "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/jwt"
)

func TestStreamInProcessOnlySendsTheUsersSignals(t *testing.T) {
	h, err := New(&config.Config{
		Token:  cfg.TokenConfig{Secret: "01234567890123456789012345678901", Issuer: "test", Audience: "test", TTL: time.Hour},
		Cookie: cfg.CookieConfig{Name: "session"},
	}, &fakeService{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	bus, user := memory.NewBus(), uuid.NewString()
	h.UseInProcessSignals(func(id string) *memory.Subscription { return bus.Subscribe("live."+id, 4) })
	server := httptest.NewServer(h.Routes())
	defer server.Close()
	token, err := h.token.(*jwt.TokenService).Issue(t.Context(), jwt.Claims{UserID: user})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	// The response headers arrive once the handler has subscribed.
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	bus.Publish("live."+uuid.NewString(), []byte(`{"id":"other"}`))
	bus.Publish("live."+user, []byte(`{"id":"mine"}`))
	scanner := bufio.NewScanner(res.Body)
	for scanner.Scan() {
		if data, ok := strings.CutPrefix(scanner.Text(), "data: "); ok {
			if data != `{"id":"mine"}` {
				t.Errorf("got %s", data)
			}
			return
		}
	}
	t.Fatalf("no signal received: %v", scanner.Err())
}
