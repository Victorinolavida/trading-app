package ordershandler

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/gateway/config"
	"github.com/victorinolavida/pkg/broker/memory"
	cfg "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/jwt"
)

func TestStreamOrderBookInProcess(t *testing.T) {
	bus, securityID := memory.NewBus(), uuid.NewString()
	service := &depthService{onRead: func() error {
		bus.Publish("book."+securityID, []byte(`{"sequence":7,"payload":{"security_id":"`+securityID+`","bid":[{"price":"99","quantity":1800}]}}`))
		return nil
	}}
	h, err := NewOrdersHandler(&config.Config{
		Token:  cfg.TokenConfig{Secret: "01234567890123456789012345678901", Issuer: "test", Audience: "test", TTL: time.Hour},
		Cookie: cfg.CookieConfig{Name: "session"},
	}, service, validator.New(), nil)
	require.NoError(t, err)
	h.UseInProcessUpdates(func(id string) *memory.Subscription { return bus.Subscribe("book."+id, 4) })
	server := httptest.NewServer(h.Routes())
	defer server.Close()

	token, err := h.jwtService.(*jwt.TokenService).Issue(t.Context(), jwt.Claims{UserID: uuid.NewString()})
	require.NoError(t, err)
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/securities/"+securityID+"/book", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()

	var updates []orderBookUpdate
	scanner := bufio.NewScanner(res.Body)
	for len(updates) < 2 && scanner.Scan() {
		if data, ok := strings.CutPrefix(scanner.Text(), "data: "); ok {
			var update orderBookUpdate
			require.NoError(t, json.Unmarshal([]byte(data), &update))
			updates = append(updates, update)
		}
	}
	require.Len(t, updates, 2, "the update published during the snapshot read was lost: %v", scanner.Err())
	require.Equal(t, int64(0), updates[0].Sequence, "the snapshot must come first")
	require.Equal(t, int64(7), updates[1].Sequence)
	require.Equal(t, int64(1800), updates[1].Payload.Bids[0].Quantity)
}
