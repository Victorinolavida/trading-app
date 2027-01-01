package securities

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/orders/internal/domainerrors"
	securitypb "github.com/victorinolavida/proto/security"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type failingClient struct {
	securitypb.AuthServiceClient
	err error
}

func (f failingClient) GetByParams(context.Context, *securitypb.ListSecuritiesRequest, ...grpc.CallOption) (*securitypb.Security, error) {
	return nil, f.err
}

func TestUnknownSecurityIsReportedAsNotFound(t *testing.T) {
	unavailable := status.Error(codes.Unavailable, "connection refused")
	for _, tc := range []struct{ err, want error }{
		{status.Error(codes.NotFound, "security not found"), domainerrors.ErrSecurityNotFound},
		{unavailable, unavailable},
	} {
		s := &Service{client: failingClient{err: tc.err}}
		_, err := s.GetByID(t.Context(), uuid.New())
		require.ErrorIs(t, err, tc.want)
		_, err = s.GetByISIN(t.Context(), "MX0000000000")
		require.ErrorIs(t, err, tc.want)
	}
}
