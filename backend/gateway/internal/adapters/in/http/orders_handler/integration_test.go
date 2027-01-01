package ordershandler

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/gateway/config"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	"github.com/victorinolavida/pkg/broker/rabbitmq"
	cfg "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/jwt"
)

// depthService runs onRead while the snapshot is being read.
type depthService struct {
	ports.OrdersService
	onRead func() error
}

func (s *depthService) GetMarketDepth(context.Context, dtos.GetMarketDepthRequest) (dtos.MarketDepthResponse, error) {
	return dtos.MarketDepthResponse{}, s.onRead()
}

func TestStreamOrderBookKeepsUpdatesPublishedDuringSnapshot(t *testing.T) {
	if os.Getenv("NOTIFICATION_INTEGRATION") != "1" {
		t.Skip("set NOTIFICATION_INTEGRATION=1 to run")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := rabbitmq.NewClient("amqp://guest:guest@localhost:5672/")
	require.NoError(t, err)
	defer client.Close()
	ch, err := client.Channel()
	require.NoError(t, err)
	defer ch.Close()
	exchange := "orders.test." + uuid.NewString()
	require.NoError(t, ch.ExchangeDeclare(exchange, "topic", true, false, false, false, nil))
	defer func() { _ = ch.ExchangeDelete(exchange, false, false) }()
	require.NoError(t, ch.Confirm(false))

	securityID := uuid.NewString()
	service := &depthService{onRead: func() error {
		body := fmt.Sprintf(`{"sequence":7,"payload":{"security_id":%q,"bid":[{"price":"99","quantity":1800}]}}`, securityID)
		confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx, exchange, "market.depth."+securityID, false, false, amqp.Publishing{Body: []byte(body)})
		if err != nil {
			return err
		}
		_, err = confirmation.WaitContext(ctx)
		return err
	}}
	conf := &config.Config{
		Token:  cfg.TokenConfig{Secret: "01234567890123456789012345678901", Issuer: "test", Audience: "test", TTL: time.Hour},
		Cookie: cfg.CookieConfig{Name: "session"},
	}
	conf.Publisher.Exchange = exchange
	h, err := NewOrdersHandler(conf, service, validator.New(), client)
	require.NoError(t, err)
	server := httptest.NewServer(h.Routes())
	defer server.Close()

	token, err := h.jwtService.(*jwt.TokenService).Issue(ctx, jwt.Claims{UserID: uuid.NewString()})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/securities/"+securityID+"/book", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode)

	var updates []orderBookUpdate
	scanner := bufio.NewScanner(res.Body)
	for len(updates) < 2 && scanner.Scan() {
		data, ok := strings.CutPrefix(scanner.Text(), "data: ")
		if !ok {
			continue
		}
		var update orderBookUpdate
		require.NoError(t, json.Unmarshal([]byte(data), &update))
		updates = append(updates, update)
	}
	require.Len(t, updates, 2, "the update published during the snapshot read was lost: %v", scanner.Err())
	require.Equal(t, int64(0), updates[0].Sequence, "the snapshot must come first")
	require.Equal(t, int64(7), updates[1].Sequence)
	require.Equal(t, int64(1800), updates[1].Payload.Bids[0].Quantity)
}
