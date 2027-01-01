package grpc

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/calculator/internal/adapters/out/grpc/securities"
	calculateprice "github.com/victorinolavida/calculator/internal/application/usecases/calculate_price"
	calculateyield "github.com/victorinolavida/calculator/internal/application/usecases/calculate_yield"
	getcashflows "github.com/victorinolavida/calculator/internal/application/usecases/get_cashflows"
	calculatorpb "github.com/victorinolavida/proto/calculator"
	securitypb "github.com/victorinolavida/proto/security"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var settlement = time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)

// fakeSecurities is the securities service as the calculator sees it.
type fakeSecurities struct {
	securitypb.UnimplementedAuthServiceServer
	security *securitypb.Security
	err      error
	quote    *securitypb.UDIQuote
	quoteErr error
}

func (f *fakeSecurities) GetByParams(context.Context, *securitypb.ListSecuritiesRequest) (*securitypb.Security, error) {
	return f.security, f.err
}

func (f *fakeSecurities) GetUDIQuote(_ context.Context, req *securitypb.GetUDIQuoteRequest) (*securitypb.UDIQuote, error) {
	if f.quoteErr == nil && req.GetDate() != "2027-01-05" {
		return nil, errors.New("unexpected date " + req.GetDate())
	}
	return f.quote, f.quoteErr
}

func connect(t *testing.T, register func(*grpc.Server)) *grpc.ClientConn {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	register(server)
	go server.Serve(listener)
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	return conn
}

func newClient(t *testing.T, fake *fakeSecurities) calculatorpb.CalculatorServiceClient {
	t.Helper()
	service := securities.New(connect(t, func(s *grpc.Server) { securitypb.RegisterAuthServiceServer(s, fake) }))
	handler := NewCalculatorGRPCHandler(calculateprice.New(service, service), calculateyield.New(service), getcashflows.New(service))
	return calculatorpb.NewCalculatorServiceClient(connect(t, func(s *grpc.Server) { calculatorpb.RegisterCalculatorServiceServer(s, handler) }))
}

func security(name, currency string) *securitypb.Security {
	return &securitypb.Security{Name: name, SecurityType: "M", Currency: currency, NominalValue: 100, MaturityDate: timestamppb.New(settlement.AddDate(1, 0, 0))}
}

func TestPriceYieldAndCashflows(t *testing.T) {
	client := newClient(t, &fakeSecurities{security: security("UDI 5", "UDI"), quote: &securitypb.UDIQuote{Value: "8.5"}})
	id, date := uuid.NewString(), settlement.Format(time.RFC3339)

	price, err := client.Price(t.Context(), &calculatorpb.PriceRequest{SecurityId: id, SettlementDate: date, Yield: "0.05"})
	require.NoError(t, err)
	require.NotEmpty(t, price.GetCleanPrice())
	require.NotEqual(t, price.GetCleanPrice(), price.GetMxnValue())

	// Solving for the yield of that price gives the original yield.
	yield, err := client.Yield(t.Context(), &calculatorpb.YieldRequest{SecurityId: id, SettlementDate: date, CleanPrice: price.GetCleanPrice()})
	require.NoError(t, err)
	require.Regexp(t, `^0\.0(50000|49999)`, yield.GetYield())

	flows, err := client.Cashflows(t.Context(), &calculatorpb.CashflowsRequest{SecurityId: id, SettlementDate: date})
	require.NoError(t, err)
	require.Len(t, flows.GetCashflows(), 3)
	last := flows.GetCashflows()[2]
	require.Equal(t, "2028-01-05T00:00:00Z", last.GetDate())
	require.Equal(t, "102.527778", last.GetAmount())
}

func TestPriceErrorCodes(t *testing.T) {
	id, date := uuid.NewString(), settlement.Format(time.RFC3339)
	udi := security("UDI 5", "UDI")
	for _, tc := range []struct {
		name    string
		fake    fakeSecurities
		req     *calculatorpb.PriceRequest
		code    codes.Code
		message string
	}{
		{"bad id", fakeSecurities{}, &calculatorpb.PriceRequest{SecurityId: "x", SettlementDate: date, Yield: "0.05"}, codes.InvalidArgument, "invalid security_id"},
		{"bad date", fakeSecurities{}, &calculatorpb.PriceRequest{SecurityId: id, SettlementDate: "2027-01-05", Yield: "0.05"}, codes.InvalidArgument, "invalid settlement_date"},
		{"bad yield", fakeSecurities{}, &calculatorpb.PriceRequest{SecurityId: id, SettlementDate: date, Yield: "x"}, codes.InvalidArgument, "invalid yield"},
		{"unknown security", fakeSecurities{err: status.Error(codes.NotFound, "")}, nil, codes.InvalidArgument, "security not found"},
		{"no quote", fakeSecurities{security: udi, quoteErr: status.Error(codes.NotFound, "")}, nil, codes.OK, ""},
		{"invalid quote", fakeSecurities{security: udi, quote: &securitypb.UDIQuote{Value: "0"}}, nil, codes.Internal, "internal error"},
		{"invalid nominal", fakeSecurities{security: &securitypb.Security{NominalValue: -1, MaturityDate: timestamppb.New(settlement)}}, nil, codes.Internal, "internal error"},
		{"no maturity", fakeSecurities{security: &securitypb.Security{NominalValue: 100}}, nil, codes.Internal, "internal error"},
		{"securities fails", fakeSecurities{err: errors.New("secret detail")}, nil, codes.Internal, "internal error"},
		{"securities unavailable", fakeSecurities{err: status.Error(codes.Unavailable, "secret detail")}, nil, codes.Unavailable, "securities service unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.req
			if req == nil {
				req = &calculatorpb.PriceRequest{SecurityId: id, SettlementDate: date, Yield: "0.05"}
			}
			_, err := newClient(t, &tc.fake).Price(t.Context(), req)
			require.Equal(t, tc.code, status.Code(err))
			require.Equal(t, tc.message, status.Convert(err).Message())
		})
	}
}

func TestUnknownSecurityIsRejectedByEveryCalculation(t *testing.T) {
	client := newClient(t, &fakeSecurities{err: status.Error(codes.NotFound, "security not found")})
	id, date := uuid.NewString(), settlement.Format(time.RFC3339)
	_, priceErr := client.Price(t.Context(), &calculatorpb.PriceRequest{SecurityId: id, SettlementDate: date, Yield: "0.05"})
	_, yieldErr := client.Yield(t.Context(), &calculatorpb.YieldRequest{SecurityId: id, SettlementDate: date, CleanPrice: "99"})
	_, cashflowsErr := client.Cashflows(t.Context(), &calculatorpb.CashflowsRequest{SecurityId: id})
	for _, err := range []error{priceErr, yieldErr, cashflowsErr} {
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		require.Equal(t, "security not found", status.Convert(err).Message())
	}
}
