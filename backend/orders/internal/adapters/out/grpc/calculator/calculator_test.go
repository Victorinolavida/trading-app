package calculator

import (
	"context"
	"errors"
	"testing"

	"github.com/victorinolavida/orders/internal/domainerrors"
	calculatorpb "github.com/victorinolavida/proto/calculator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeCalculator struct {
	calculatorpb.CalculatorServiceClient
}

func (fakeCalculator) Price(_ context.Context, req *calculatorpb.PriceRequest, _ ...grpc.CallOption) (*calculatorpb.PriceResponse, error) {
	return &calculatorpb.PriceResponse{CleanPrice: "price of " + req.GetYield(), MxnValue: "other"}, nil
}

func (fakeCalculator) Yield(_ context.Context, req *calculatorpb.YieldRequest, _ ...grpc.CallOption) (*calculatorpb.YieldResponse, error) {
	return &calculatorpb.YieldResponse{Yield: "yield of " + req.GetCleanPrice()}, nil
}

func TestCalculate(t *testing.T) {
	c := &Client{client: fakeCalculator{}}
	for _, tc := range []struct{ field, want string }{
		{"yield", "price of 1"},
		{"clean_price", "yield of 1"},
	} {
		if got, err := c.Calculate(t.Context(), "security", "date", tc.field, "1"); err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v", tc.field, got, err)
		}
	}
	if _, err := c.Calculate(t.Context(), "security", "date", "other", "1"); err == nil {
		t.Error("accepted an unsupported field")
	}
}

type failingCalculator struct {
	calculatorpb.CalculatorServiceClient
	err error
}

func (f failingCalculator) Price(context.Context, *calculatorpb.PriceRequest, ...grpc.CallOption) (*calculatorpb.PriceResponse, error) {
	return nil, f.err
}

func (f failingCalculator) Yield(context.Context, *calculatorpb.YieldRequest, ...grpc.CallOption) (*calculatorpb.YieldResponse, error) {
	return nil, f.err
}

func TestCalculateTranslatesErrors(t *testing.T) {
	internal := status.Error(codes.Internal, "internal error")
	for _, tc := range []struct {
		err, want error
		message   string
	}{
		{status.Error(codes.InvalidArgument, "settlement date is after maturity"), domainerrors.ErrNotComputable, "could not calculate price or yield: settlement date is after maturity"},
		{status.Error(codes.Unavailable, "connection refused"), domainerrors.ErrCalculatorUnavailable, "calculator unavailable: connection refused"},
		{internal, internal, internal.Error()},
	} {
		for _, field := range []string{"yield", "clean_price"} {
			_, err := (&Client{client: failingCalculator{err: tc.err}}).Calculate(t.Context(), "security", "date", field, "1")
			if !errors.Is(err, tc.want) || err.Error() != tc.message {
				t.Errorf("%s: got %v, want %q", field, err, tc.message)
			}
		}
	}
}
