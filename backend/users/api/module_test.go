package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/require"

	"github.com/victorinolavida/auth/config"
	"github.com/victorinolavida/auth/internal/application/ports"
	"github.com/victorinolavida/auth/internal/domainerrors"
	"github.com/victorinolavida/pkg/apperror"
	"github.com/victorinolavida/pkg/requestmeta"
)

type resetStub struct{ requestErr, confirmErr error }

func (s resetStub) Request(context.Context, string) error         { return s.requestErr }
func (s resetStub) Confirm(context.Context, string, string) error { return s.confirmErr }

func TestPasswordResetUnavailable(t *testing.T) {
	m := &Module{}
	require.ErrorIs(t, m.RequestPasswordReset(context.Background(), ""), errResetDisabled)
	require.ErrorIs(t, m.ConfirmPasswordReset(context.Background(), "", ""), errResetDisabled)
}

func TestPasswordResetRequestDoesNotRevealDeliveryErrors(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)
	m := &Module{passwordReset: resetStub{requestErr: errors.New("delivery failure")}}
	require.NoError(t, m.RequestPasswordReset(context.Background(), "user@example.com"))
	require.Contains(t, logs.String(), "delivery failure", "the reason must be in the log")
}

func TestPasswordResetInvalidToken(t *testing.T) {
	m := &Module{passwordReset: resetStub{confirmErr: ports.ErrInvalidResetToken}}
	err := m.ConfirmPasswordReset(context.Background(), "", "")
	require.Equal(t, apperror.InvalidArgument, apperror.KindOf(err))
}

func TestDevelopmentEmailProvidersAreRejectedInProduction(t *testing.T) {
	for _, provider := range []string{"mock", "mailpit"} {
		_, err := newEmailSender(Deps{Env: "production", PasswordReset: config.PasswordReset{Provider: provider}})
		require.ErrorContains(t, err, "development-only")
	}
}

func TestAuthFailuresAreLoggedWithTheirOrigin(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ctx := context.WithValue(context.Background(), middleware.RequestIDKey, "request-123")
	ctx = requestmeta.WithClientIP(ctx, "192.0.2.1")
	err := fail(ctx, "login", domainerrors.ErrInvalidCredentials)

	require.Equal(t, apperror.Unauthenticated, apperror.KindOf(err))
	require.Contains(t, logs.String(), `"request_id":"request-123"`)
	require.Contains(t, logs.String(), `"client_ip":"192.0.2.1"`)
}
