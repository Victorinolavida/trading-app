package api

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/victorinolavida/pkg/apperror"
)

type failingProvider struct{ err error }

func (f failingProvider) GetByID(context.Context, uuid.UUID) (SecurityInfo, error) {
	return SecurityInfo{}, f.err
}
func (f failingProvider) GetByISIN(context.Context, string) (SecurityInfo, error) {
	return SecurityInfo{}, f.err
}
func (f failingProvider) CleanPrice(context.Context, string, string, string) (string, error) {
	return "", f.err
}
func (f failingProvider) Yield(context.Context, string, string, string) (string, error) {
	return "", f.err
}

func requireAppError(t *testing.T, err error, kind apperror.Kind, message string) {
	t.Helper()
	appErr, ok := apperror.As(err)
	require.True(t, ok, "unclassified error: %v", err)
	require.Equal(t, kind, appErr.Kind)
	require.Equal(t, message, appErr.Message)
}

func TestSecurityErrors(t *testing.T) {
	for _, tc := range []struct {
		err     error
		kind    apperror.Kind
		message string
	}{
		{apperror.New(apperror.NotFound, "no such row"), apperror.InvalidArgument, "security not found"},
		{errors.New("down"), apperror.Internal, "orders request failed"},
	} {
		adapter := securityAdapter{failingProvider{tc.err}}
		_, err := adapter.GetByID(t.Context(), uuid.New())
		requireAppError(t, mapError(err), tc.kind, tc.message)
		_, err = adapter.GetByISIN(t.Context(), "MX0000000000")
		requireAppError(t, mapError(err), tc.kind, tc.message)
	}
}

func TestCalculatorErrors(t *testing.T) {
	for _, tc := range []struct {
		err     error
		kind    apperror.Kind
		message string
	}{
		{apperror.New(apperror.InvalidArgument, "settlement date is after maturity"), apperror.InvalidArgument, "could not calculate price or yield: settlement date is after maturity"},
		{apperror.New(apperror.Unavailable, "down"), apperror.Unavailable, "calculator unavailable: down"},
		{apperror.New(apperror.Internal, "calculation failed"), apperror.Internal, "orders request failed"},
		{errors.New("unexpected"), apperror.Internal, "orders request failed"},
	} {
		for _, field := range []string{"yield", "clean_price"} {
			_, err := calculatorAdapter{failingProvider{tc.err}}.Calculate(t.Context(), "security", "date", field, "1")
			requireAppError(t, mapError(err), tc.kind, tc.message)
		}
	}
}

func TestInvalidQuantityIsExplained(t *testing.T) {
	_, err := (&Module{}).CreateOrder(t.Context(), CreateOrderCommand{TraderID: uuid.NewString(), SecurityID: uuid.NewString()})
	requireAppError(t, err, apperror.InvalidArgument, "invalid quantity: must be an integer greater than 0")
}
