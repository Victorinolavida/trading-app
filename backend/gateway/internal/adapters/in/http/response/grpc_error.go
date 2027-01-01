package response

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/victorinolavida/pkg/apperror"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// MapGRPCError translates an error returned by a downstream gRPC service into
// the HTTP status code and the message that the client receives.
//
// It is the anti-corruption boundary of the gateway: codes coming from other
// services never leak to the API consumer as gRPC semantics.
func MapGRPCError(err error) (int, string) {
	if err == nil {
		return http.StatusInternalServerError, "something went wrong"
	}

	if errors.Is(err, context.Canceled) {
		return http.StatusRequestTimeout, "request canceled"
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout, "upstream service timeout"
	}

	// Modules running in the same process return apperror values instead.
	if appErr, ok := apperror.As(err); ok {
		return mapAppError(appErr)
	}

	st, ok := status.FromError(err)
	if !ok {
		return http.StatusBadGateway, "upstream service error"
	}

	switch st.Code() {
	case codes.InvalidArgument:
		return http.StatusBadRequest, st.Message()
	case codes.Unauthenticated:
		return http.StatusUnauthorized, st.Message()
	case codes.PermissionDenied:
		return http.StatusForbidden, st.Message()
	case codes.NotFound:
		return http.StatusNotFound, st.Message()
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		return http.StatusConflict, st.Message()
	case codes.ResourceExhausted:
		return http.StatusTooManyRequests, st.Message()
	case codes.Unavailable:
		return http.StatusServiceUnavailable, "upstream service unavailable"
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout, "upstream service timeout"
	case codes.Canceled:
		return http.StatusRequestTimeout, "request canceled"
	default:
		return http.StatusInternalServerError, "something went wrong"
	}
}

func mapAppError(err *apperror.Error) (int, string) {
	switch err.Kind {
	case apperror.InvalidArgument:
		return http.StatusBadRequest, err.Message
	case apperror.Unauthenticated:
		return http.StatusUnauthorized, err.Message
	case apperror.PermissionDenied:
		return http.StatusForbidden, err.Message
	case apperror.NotFound:
		return http.StatusNotFound, err.Message
	case apperror.Conflict:
		return http.StatusConflict, err.Message
	case apperror.ResourceExhausted:
		return http.StatusTooManyRequests, err.Message
	case apperror.Unavailable:
		return http.StatusServiceUnavailable, "upstream service unavailable"
	default:
		return http.StatusInternalServerError, "something went wrong"
	}
}

// RenderGRPCError maps a gRPC error and writes it as an HTTP error response.
func RenderGRPCError(w http.ResponseWriter, r *http.Request, err error) {
	statusCode, message := MapGRPCError(err)

	if statusCode >= http.StatusInternalServerError {
		args := []any{slog.Any("error", err)}
		if r != nil {
			if reqID := middleware.GetReqID(r.Context()); reqID != "" {
				args = append(args, slog.String("request_id", reqID))
			}
		}
		slog.Error("upstream service error", args...)
	}

	RenderError(w, statusCode, message)
}
