package authhandler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/gateway/config"
	"github.com/victorinolavida/gateway/internal/adapters/in/http/response"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	pkgconfig "github.com/victorinolavida/pkg/config"
)

type stubAuthService struct {
	loginResult    dtos.AuthUserResponse
	loginErr       error
	registerResult dtos.AuthUserResponse
	registerErr    error
	whoamiResult   dtos.WhoamiUserResponse
	whoamiErr      error
	resetEmail     string
	resetToken     string
	resetPassword  string
}

func (s *stubAuthService) Login(context.Context, dtos.LoginRequest) (dtos.AuthUserResponse, error) {
	return s.loginResult, s.loginErr
}

func (s *stubAuthService) Register(context.Context, dtos.RegisterRequest) (dtos.AuthUserResponse, error) {
	return s.registerResult, s.registerErr
}

func (s *stubAuthService) Whoami(context.Context, dtos.WhoamiUserRequest) (dtos.WhoamiUserResponse, error) {
	return s.whoamiResult, s.whoamiErr
}

func (s *stubAuthService) RequestPasswordReset(_ context.Context, email string) error {
	s.resetEmail = email
	return nil
}
func (s *stubAuthService) ConfirmPasswordReset(_ context.Context, token, password string) error {
	s.resetToken = token
	s.resetPassword = password
	return nil
}

func TestPasswordResetEndpoints(t *testing.T) {
	service := &stubAuthService{}
	handler, err := NewAuthHandler(validTestConfig(), service, response.NewValidator())
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodPost, "/password-reset/request", strings.NewReader(`{"email":"user@example.com"}`))
	request.RemoteAddr = "192.0.2.1:1000"
	recorder := httptest.NewRecorder()
	handler.Routes().ServeHTTP(recorder, request)
	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Equal(t, "user@example.com", service.resetEmail)
	request = httptest.NewRequest(http.MethodPost, "/password-reset/confirm", strings.NewReader(`{"token":"token","new_password":"new-password"}`))
	request.RemoteAddr = "192.0.2.2:1000"
	recorder = httptest.NewRecorder()
	handler.Routes().ServeHTTP(recorder, request)
	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Equal(t, "token", service.resetToken)
	require.Equal(t, "new-password", service.resetPassword)
}

func TestPasswordResetLimitsEachVisitorBehindAProxy(t *testing.T) {
	// requests sends reset requests for different emails through one proxy and
	// returns the last status.
	requests := func(handler *AuthHandler, clientIP string, count int) int {
		status := 0
		for i := range count {
			request := httptest.NewRequest(http.MethodPost, "/password-reset/request", strings.NewReader(fmt.Sprintf(`{"email":"%d-%d@example.com"}`, len(clientIP), i)))
			request.RemoteAddr = "172.18.0.2:1000"
			request.Header.Set("X-Real-IP", clientIP)
			recorder := httptest.NewRecorder()
			handler.Routes().ServeHTTP(recorder, request)
			status = recorder.Code
		}
		return status
	}
	newHandler := func(header string) *AuthHandler {
		conf := validTestConfig()
		conf.Server.ClientIPHeader = header
		handler, err := NewAuthHandler(conf, &stubAuthService{}, response.NewValidator())
		require.NoError(t, err)
		return handler
	}

	handler := newHandler("X-Real-IP")
	require.Equal(t, http.StatusTooManyRequests, requests(handler, "192.0.2.1", 11))
	require.Equal(t, http.StatusNoContent, requests(handler, "2001:db8::1", 1), "another visitor must not be limited")

	// The header is not trusted unless it is configured, so changing it does not
	// avoid the limit.
	handler = newHandler("")
	require.Equal(t, http.StatusNoContent, requests(handler, "192.0.2.1", 10))
	require.Equal(t, http.StatusTooManyRequests, requests(handler, "2001:db8::1", 1))
}

func TestClientAddress(t *testing.T) {
	conf := validTestConfig()
	conf.Server.ClientIPHeader = "X-Real-IP"
	handler, err := NewAuthHandler(conf, &stubAuthService{}, response.NewValidator())
	require.NoError(t, err)
	for value, want := range map[string]string{
		"192.0.2.1":             "192.0.2.1",
		"192.0.2.1, 172.18.0.9": "192.0.2.1",
		"::ffff:192.0.2.1":      "192.0.2.1",
		"not an address":        "172.18.0.2",
		"":                      "172.18.0.2",
	} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.RemoteAddr = "172.18.0.2:1000"
		request.Header.Set("X-Real-IP", value)
		assert.Equal(t, want, handler.clientAddress(request), value)
	}
}

func validTestConfig() *config.Config {
	return &config.Config{
		Token: pkgconfig.TokenConfig{
			Secret:   "test-secret-0123456789-abcdefghijklmnopqrstuvwxyz-ABCDEFGHIJ",
			Issuer:   "test-issuer",
			Audience: "test-audience",
			TTL:      15 * 60 * 1e9,
		},
	}
}

func TestNewAuthHandler_MissingValidator(t *testing.T) {
	handler, err := NewAuthHandler(validTestConfig(), &stubAuthService{}, nil)

	assert.ErrorIs(t, err, ErrMissingValidator)
	assert.Nil(t, handler)
}

func TestNewAuthHandler(t *testing.T) {
	handler, err := NewAuthHandler(validTestConfig(), &stubAuthService{}, response.NewValidator())

	require.NoError(t, err)
	assert.NotNil(t, handler)
}

func TestAuthHandler_Login(t *testing.T) {
	service := &stubAuthService{
		loginResult: dtos.AuthUserResponse{
			UserID:    "user-1",
			FirstName: "Jane",
			LastName:  "Doe",
			Token:     "a-token",
		},
	}
	handler, err := NewAuthHandler(validTestConfig(), service, response.NewValidator())
	require.NoError(t, err)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"jane@example.com","password":"secret"}`))

	handler.Login(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var body AuthUserResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, AuthUserResponse{
		UserID:    "user-1",
		FirstName: "Jane",
		LastName:  "Doe",
		Token:     "a-token",
	}, body)
}

func TestAuthHandler_LoginValidationError(t *testing.T) {
	handler, err := NewAuthHandler(validTestConfig(), &stubAuthService{}, response.NewValidator())
	require.NoError(t, err)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"not-an-email","password":""}`))

	handler.Login(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Contains(t, rr.Body.String(), "must be a valid email")
	assert.Contains(t, rr.Body.String(), "is required")
}

func TestAuthHandler_LoginUpstreamError(t *testing.T) {
	service := &stubAuthService{loginErr: errors.New("boom")}
	handler, err := NewAuthHandler(validTestConfig(), service, response.NewValidator())
	require.NoError(t, err)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"jane@example.com","password":"secret"}`))

	handler.Login(rr, req)

	// a non gRPC error is a broken upstream, not a bug of the gateway
	assert.Equal(t, http.StatusBadGateway, rr.Code)
}

func TestAuthHandler_Routes(t *testing.T) {
	handler, err := NewAuthHandler(validTestConfig(), &stubAuthService{}, response.NewValidator())
	require.NoError(t, err)

	assert.Equal(t, "/auth", handler.BasePath())

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"jane@example.com","password":"secret"}`))

	handler.Routes().ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

var _ ports.AuthService = (*stubAuthService)(nil)
