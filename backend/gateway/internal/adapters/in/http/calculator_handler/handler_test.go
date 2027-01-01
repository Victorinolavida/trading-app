package calculatorhandler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/victorinolavida/gateway/config"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	cfg "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/jwt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeService struct {
	got any
	err error
}

func (f *fakeService) Price(_ context.Context, req dtos.PriceRequest) (dtos.PriceResponse, error) {
	f.got = req
	return dtos.PriceResponse{CleanPrice: "1", AccruedInterest: "2", DirtyPrice: "3", MXNValue: "4"}, f.err
}
func (f *fakeService) Yield(_ context.Context, req dtos.YieldRequest) (float64, error) {
	f.got = req
	return 0.085, f.err
}
func (f *fakeService) Cashflows(_ context.Context, req dtos.CashflowsRequest) ([]dtos.CashFlow, error) {
	f.got = req
	return []dtos.CashFlow{{Date: "2027-01-05T00:00:00Z", Amount: "4"}}, f.err
}
func (*fakeService) Close() error { return nil }

func TestRoutes(t *testing.T) {
	conf := &config.Config{Token: cfg.TokenConfig{Secret: "01234567890123456789012345678901", Issuer: "test", Audience: "test", TTL: time.Hour}, Cookie: cfg.CookieConfig{Name: "session"}}
	for _, tc := range []struct {
		name, path, body string
		err              error
		code             int
		want             string
		request          any
	}{
		{"price", "/price", `{"security_id":"s","settlement_date":"d","yield":"0.1"}`, nil, http.StatusOK,
			`{"clean_price":"1","accrued_interest":"2","dirty_price":"3","mxn_value":"4"}`, dtos.PriceRequest{SecurityID: "s", SettlementDate: "d", Yield: "0.1"}},
		{"yield is a bare number", "/yield", `{"security_id":"s","settlement_date":"d","clean_price":"99"}`, nil, http.StatusOK,
			`0.085`, dtos.YieldRequest{SecurityID: "s", SettlementDate: "d", CleanPrice: "99"}},
		{"cashflows is a list", "/cashflows", `{"security_id":"s"}`, nil, http.StatusOK,
			`[{"date":"2027-01-05T00:00:00Z","rate":"4"}]`, dtos.CashflowsRequest{SecurityID: "s"}},
		{"price without yield", "/price", `{"security_id":"s","settlement_date":"d"}`, nil, http.StatusBadRequest, "missing required", nil},
		{"yield without price", "/yield", `{"security_id":"s","settlement_date":"d"}`, nil, http.StatusBadRequest, "missing required", nil},
		{"price without date", "/price", `{"security_id":"s","yield":"0.1"}`, nil, http.StatusBadRequest, "missing required", nil},
		{"cashflows without security", "/cashflows", `{}`, nil, http.StatusBadRequest, "missing required", nil},
		{"rejected by the service", "/cashflows", `{"security_id":"s"}`, status.Error(codes.InvalidArgument, "security not found"), http.StatusBadRequest, "security not found", dtos.CashflowsRequest{SecurityID: "s"}},
		{"service unavailable", "/cashflows", `{"security_id":"s"}`, status.Error(codes.Unavailable, ""), http.StatusServiceUnavailable, "unavailable", dtos.CashflowsRequest{SecurityID: "s"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeService{err: tc.err}
			h, err := NewCalculatorHandler(conf, service)
			if err != nil {
				t.Fatal(err)
			}
			send := func(token string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+token)
				res := httptest.NewRecorder()
				h.Routes().ServeHTTP(res, req)
				return res
			}
			if res := send("invalid"); res.Code != http.StatusUnauthorized || service.got != nil {
				t.Fatalf("unauthenticated request got %d", res.Code)
			}
			token, err := h.jwt.(*jwt.TokenService).Issue(t.Context(), jwt.Claims{UserID: "user"})
			if err != nil {
				t.Fatal(err)
			}
			res := send(token)
			// The gateway indents its JSON.
			body := strings.NewReplacer("\n", "", "\t", "", "\": ", "\":").Replace(res.Body.String())
			if res.Code != tc.code || !strings.Contains(body, tc.want) || service.got != tc.request {
				t.Fatalf("got %d %s for %+v", res.Code, res.Body, service.got)
			}
		})
	}
}
