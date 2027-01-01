package api

import (
	"context"
	"errors"
	"log/slog"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/victorinolavida/auth/internal/application/ports"
	"github.com/victorinolavida/auth/internal/domainerrors"
	"github.com/victorinolavida/pkg/apperror"
	"github.com/victorinolavida/pkg/requestmeta"
)

// fail classifies err and logs rejected requests with their origin. Internal
// errors are logged by the caller that renders them.
func fail(ctx context.Context, operation string, err error) error {
	mapped := mapError(err)
	attrs := []any{slog.String("operation", operation), slog.String("kind", mapped.Kind.String())}
	for _, attr := range []struct{ key, value string }{
		{"request_id", middleware.GetReqID(ctx)},
		{"client_ip", requestmeta.ClientIP(ctx)},
		{"user_agent", requestmeta.UserAgent(ctx)},
		{"user_id", requestmeta.UserID(ctx)},
	} {
		if attr.value != "" {
			attrs = append(attrs, slog.String(attr.key, attr.value))
		}
	}

	switch mapped.Kind {
	case apperror.Internal:
	case apperror.InvalidArgument, apperror.Conflict:
		slog.Warn("users request rejected", append(attrs, slog.Any("error", err))...)
	case apperror.Unauthenticated, apperror.PermissionDenied:
		slog.Warn("users auth failure", attrs...)
	default:
		slog.Debug("users request error", attrs...)
	}
	return mapped
}

func mapError(err error) *apperror.Error {
	if appErr, ok := apperror.As(err); ok {
		return appErr
	}
	switch {
	case errors.Is(err, ports.ErrInvalidResetToken):
		return apperror.Wrap(apperror.InvalidArgument, "invalid or expired password reset token", err)
	case errors.Is(err, domainerrors.ErrInvalidEmail),
		errors.Is(err, domainerrors.ErrNameTooShort),
		errors.Is(err, domainerrors.ErrNameTooLong),
		errors.Is(err, domainerrors.ErrPasswordTooShort),
		errors.Is(err, domainerrors.ErrPasswordTooLong):
		return apperror.Wrap(apperror.InvalidArgument, err.Error(), err)
	case errors.Is(err, domainerrors.ErrEmailAlreadyRegister):
		return apperror.Wrap(apperror.Conflict, err.Error(), err)
	case errors.Is(err, domainerrors.ErrInvalidCredentials):
		// Keep it generic to avoid user enumeration.
		return apperror.Wrap(apperror.Unauthenticated, "invalid credentials", err)
	case errors.Is(err, domainerrors.ErrUnauthenticated):
		return apperror.Wrap(apperror.Unauthenticated, "unauthenticated", err)
	case errors.Is(err, domainerrors.ErrUserNotFound):
		return apperror.Wrap(apperror.NotFound, "user not found", err)
	default:
		return apperror.Wrap(apperror.Internal, "users request failed", err)
	}
}
