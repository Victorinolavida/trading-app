package domain

import (
	"fmt"

	"github.com/shopspring/decimal"
	"github.com/victorinolavida/pkg/broker"
)

type EventType string

const (
	OrderBookSnapshot EventType = "market.depth"
)

// Event represents a publishable domain event.
type Event interface {
	EventType() string
}

var _ Event = (*MarketDepthEvent)(nil)
var _ broker.Eventable = (*MarketDepthEvent)(nil)

type MarketDepthEvent struct {
	Ask        []*MarketDepthSideEvent `json:"ask"`
	Bid        []*MarketDepthSideEvent `json:"bid"`
	SecurityID string                  `json:"security_id"`
}

type MarketDepthSideEvent struct {
	Price           string `json:"price"`
	AggNominalValue string `json:"nominal_value"`
	AggQuantity     int64  `json:"quantity"`
	OrderCounts     int64  `json:"order_counts"`
	Direction       string `json:"direction"`
}

func NewMarketDepthEvent(securityID string, depth *MarketDepth) *MarketDepthEvent {
	event := &MarketDepthEvent{SecurityID: securityID}
	if depth == nil {
		return event
	}
	for _, side := range depth.Ask {
		event.Ask = append(event.Ask, &MarketDepthSideEvent{
			Price:           side.Price.String(),
			AggNominalValue: side.AggNominalValue.String(),
			AggQuantity:     side.AggQuantity.Value(),
			OrderCounts:     side.OrderCounts,
			Direction:       side.Direction.String(),
		})
	}
	for _, side := range depth.Bid {
		event.Bid = append(event.Bid, &MarketDepthSideEvent{
			Price:           side.Price.String(),
			AggNominalValue: side.AggNominalValue.String(),
			AggQuantity:     side.AggQuantity.Value(),
			OrderCounts:     side.OrderCounts,
			Direction:       side.Direction.String(),
		})
	}
	return event
}

// MarketDepth converts the event back to the depth it was created from.
func (m *MarketDepthEvent) MarketDepth() (*MarketDepth, error) {
	ask, err := toMarketDepthSides(m.Ask)
	if err != nil {
		return nil, err
	}
	bid, err := toMarketDepthSides(m.Bid)
	if err != nil {
		return nil, err
	}
	return &MarketDepth{Ask: ask, Bid: bid}, nil
}

func toMarketDepthSides(events []*MarketDepthSideEvent) ([]*MarketDepthSide, error) {
	sides := make([]*MarketDepthSide, 0, len(events))
	for _, event := range events {
		price, err := parseDecimal(event.Price)
		if err != nil {
			return nil, fmt.Errorf("parse price: %w", err)
		}
		nominalValue, err := parseDecimal(event.AggNominalValue)
		if err != nil {
			return nil, fmt.Errorf("parse nominal value: %w", err)
		}
		direction, err := NewDirection(event.Direction)
		if err != nil {
			return nil, err
		}
		sides = append(sides, ReconstructMarketDepth(price, nominalValue, Quantity(event.AggQuantity), direction, event.OrderCounts))
	}
	return sides, nil
}

// parseDecimal reverses Decimal.String.
func parseDecimal(s string) (Decimal, error) {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return 0, err
	}
	return Decimal(d.Mul(decimal.NewFromInt(int64(DecimalScale))).IntPart()), nil
}

func (m *MarketDepthEvent) EventType() string {
	return fmt.Sprintf("%s.%s", OrderBookSnapshot, m.SecurityID)
}
