package grpc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/orders/internal/domainerrors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestToGRPCErrorReportsDependencyFailures(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want codes.Code
	}{
		{fmt.Errorf("%w: settlement date is after maturity", domainerrors.ErrNotComputable), codes.InvalidArgument},
		{fmt.Errorf("%w: connection refused", domainerrors.ErrCalculatorUnavailable), codes.Unavailable},
		{domainerrors.ErrSecurityNotFound, codes.InvalidArgument},
		{errors.New("unexpected"), codes.Internal},
	} {
		got := toGRPCError(tc.err)
		require.Equal(t, tc.want, status.Code(got))
		require.Equal(t, tc.err.Error(), status.Convert(got).Message())
	}
}
