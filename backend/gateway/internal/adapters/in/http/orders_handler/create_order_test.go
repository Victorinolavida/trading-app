package ordershandler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/gateway/config"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	cfg "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/jwt"
)

// createOrderService records the orders it receives.
type createOrderService struct {
	ports.OrdersService
	received []dtos.CreateOrderRequest
}

func (s *createOrderService) CreateOrder(_ context.Context, req dtos.CreateOrderRequest) (dtos.OrderResponse, error) {
	s.received = append(s.received, req)
	return dtos.OrderResponse{}, nil
}

func TestCreateOrderAlwaysUsesTheAuthenticatedTrader(t *testing.T) {
	service := &createOrderService{}
	h, err := NewOrdersHandler(&config.Config{
		Token:  cfg.TokenConfig{Secret: "01234567890123456789012345678901", Issuer: "test", Audience: "test", TTL: time.Hour},
		Cookie: cfg.CookieConfig{Name: "session"},
	}, service, validator.New(), nil)
	require.NoError(t, err)

	userID := uuid.NewString()
	token, err := h.jwtService.(*jwt.TokenService).Issue(t.Context(), jwt.Claims{UserID: userID})
	require.NoError(t, err)

	tests := map[string]string{
		"trader_id omitted":         ``,
		"trader_id of another user": `"trader_id":"` + uuid.NewString() + `",`,
	}
	for name, traderField := range tests {
		t.Run(name, func(t *testing.T) {
			service.received = nil
			body := `{` + traderField + `"security_id":"` + uuid.NewString() + `","direction":"bid","order_type":"limit","price":"99","quantity":1,"expiration":"1h"}`
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+token)
			res := httptest.NewRecorder()
			h.Routes().ServeHTTP(res, req)

			require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
			require.Len(t, service.received, 1)
			require.Equal(t, userID, service.received[0].TraderID)
		})
	}
}
