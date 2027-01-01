package calculator

import (
	"context"
	"fmt"

	"github.com/victorinolavida/orders/internal/domainerrors"
	calculatorpb "github.com/victorinolavida/proto/calculator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Client struct {
	client calculatorpb.CalculatorServiceClient
}

func New(conn grpc.ClientConnInterface) *Client {
	return &Client{client: calculatorpb.NewCalculatorServiceClient(conn)}
}

// toDomainError keeps the calculator's explanation when the input is at fault.
func toDomainError(err error) error {
	switch st := status.Convert(err); st.Code() {
	case codes.InvalidArgument:
		return fmt.Errorf("%w: %s", domainerrors.ErrNotComputable, st.Message())
	case codes.Unavailable:
		return fmt.Errorf("%w: %s", domainerrors.ErrCalculatorUnavailable, st.Message())
	default:
		return err
	}
}

// Calculate returns the clean price of a yield, or the yield of a clean_price.
func (c *Client) Calculate(ctx context.Context, securityID, settlement, field, value string) (string, error) {
	switch field {
	case "yield":
		res, err := c.client.Price(ctx, &calculatorpb.PriceRequest{SecurityId: securityID, SettlementDate: settlement, Yield: value})
		if err != nil {
			return "", toDomainError(err)
		}
		return res.GetCleanPrice(), nil
	case "clean_price":
		res, err := c.client.Yield(ctx, &calculatorpb.YieldRequest{SecurityId: securityID, SettlementDate: settlement, CleanPrice: value})
		if err != nil {
			return "", toDomainError(err)
		}
		return res.GetYield(), nil
	default:
		return "", fmt.Errorf("calculator: unsupported field %q", field)
	}
}
