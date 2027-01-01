package response

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/victorinolavida/pkg/apperror"
)

func TestMapAppError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantMsg    string
	}{
		{"invalid argument", apperror.New(apperror.InvalidArgument, "invalid price"), http.StatusBadRequest, "invalid price"},
		{"unauthenticated", apperror.New(apperror.Unauthenticated, "invalid credentials"), http.StatusUnauthorized, "invalid credentials"},
		{"permission denied", apperror.New(apperror.PermissionDenied, "forbidden"), http.StatusForbidden, "forbidden"},
		{"not found", apperror.New(apperror.NotFound, "order not found"), http.StatusNotFound, "order not found"},
		{"conflict", apperror.New(apperror.Conflict, "order is no longer active"), http.StatusConflict, "order is no longer active"},
		{"resource exhausted", apperror.New(apperror.ResourceExhausted, "slow down"), http.StatusTooManyRequests, "slow down"},
		{"internal does not leak the cause", apperror.Wrap(apperror.Internal, "orders request failed", errors.New("10.0.0.1:5432 refused")), http.StatusInternalServerError, "something went wrong"},
		{"a canceled request stays canceled", apperror.Wrap(apperror.Internal, "orders request failed", context.Canceled), http.StatusRequestTimeout, "request canceled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, msg := MapGRPCError(tt.err)
			if status != tt.wantStatus || msg != tt.wantMsg {
				t.Errorf("got %d %q, want %d %q", status, msg, tt.wantStatus, tt.wantMsg)
			}
		})
	}
}
