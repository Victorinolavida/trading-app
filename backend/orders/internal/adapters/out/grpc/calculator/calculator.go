package calculator

import (
	"context"
	"fmt"

	calculatorpb "github.com/victorinolavida/proto/calculator"
	"google.golang.org/grpc"
)

type Client struct {
	client calculatorpb.CalculatorServiceClient
}

func New(conn grpc.ClientConnInterface) *Client {
	return &Client{client: calculatorpb.NewCalculatorServiceClient(conn)}
}

// Calculate returns the clean price of a yield, or the yield of a clean_price.
func (c *Client) Calculate(ctx context.Context, securityID, settlement, field, value string) (string, error) {
	switch field {
	case "yield":
		res, err := c.client.Price(ctx, &calculatorpb.PriceRequest{SecurityId: securityID, SettlementDate: settlement, Yield: value})
		if err != nil {
			return "", err
		}
		return res.GetCleanPrice(), nil
	case "clean_price":
		res, err := c.client.Yield(ctx, &calculatorpb.YieldRequest{SecurityId: securityID, SettlementDate: settlement, CleanPrice: value})
		if err != nil {
			return "", err
		}
		return res.GetYield(), nil
	default:
		return "", fmt.Errorf("calculator: unsupported field %q", field)
	}
}
