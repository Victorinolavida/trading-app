package calculator

import (
	"context"
	"testing"

	calculatorpb "github.com/victorinolavida/proto/calculator"
	"google.golang.org/grpc"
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
