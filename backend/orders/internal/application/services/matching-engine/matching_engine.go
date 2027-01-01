package matchingengine

import (
	"context"
	"log/slog"

	"github.com/victorinolavida/orders/internal/application/ports"
	"github.com/victorinolavida/orders/internal/domain"
)

type MatchingEngineService struct {
	repo          ports.OrderRepository
	cossingPolicy domain.InternalCrossingPolicy
}

func New(repo ports.OrderRepository, crossingPolicy domain.InternalCrossingPolicy) ports.MatchingEngine {
	return &MatchingEngineService{repo, crossingPolicy}
}

func (me *MatchingEngineService) canMatch(takerOrder, makerOrder *domain.Order) Rejection {
	executionResult := canExecute(takerOrder, makerOrder)
	if executionResult != MatchOK {
		return executionResult
	}

	action := me.cossingPolicy.Decide(takerOrder, makerOrder)
	if action != domain.CrossingAllow {
		return RejectInternalCrossing
	}

	return MatchOK
}

func (me *MatchingEngineService) ExecuteIncomingOrder(ctx context.Context, incomingOrder *domain.Order) ([]*domain.Order, []*domain.Trade, domain.DiscardReason, error) {
	ordersToTrade, err := me.repo.GetOrdersToTrade(ctx, incomingOrder)
	if err != nil {
		return nil, nil, domain.DiscardNone, err
	}
	matches := make([]*domain.Order, 0, len(ordersToTrade))
	trades := make([]*domain.Trade, 0, len(ordersToTrade))

	for _, order := range ordersToTrade {
		rejection := me.canMatch(incomingOrder, order)
		if rejection != MatchOK {
			slog.Debug(
				"order was rejected",
				slog.String("reason", rejection.String()),
				slog.String("order_id", order.ID().String()),
			)
			if rejection == RejectInternalCrossing {
				incomingOrder.Kill()
				return matches, trades, domain.DiscardInternalCrossing, nil
			}
			return matches, trades, killUnfilledMarketOrder(incomingOrder), nil
		}

		execution, validMatch := incomingOrder.MatchWith(order)
		if !validMatch {
			return matches, trades, killUnfilledMarketOrder(incomingOrder), nil
		}

		trade, err := domain.NewTrade(
			order.ID(),
			incomingOrder.ID(),
			execution.Price,
			execution.Qty,
			incomingOrder.Direction(),
		)
		if err != nil {
			return nil, nil, domain.DiscardNone, err
		}

		matches = append(matches, order)
		trades = append(trades, trade)

	}
	return matches, trades, killUnfilledMarketOrder(incomingOrder), nil
}

// A market order only cares about quantity: whatever is left unfilled
// after matching has no price to rest at, so it is killed.
func killUnfilledMarketOrder(order *domain.Order) domain.DiscardReason {
	if order.IsMarket() && order.Remaining() > 0 {
		order.Kill()
		return domain.DiscardInsufficientLiquidity
	}
	return domain.DiscardNone
}
