// Package api is the public boundary of the orders bounded context.
package api

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	memoryadapter "github.com/victorinolavida/orders/internal/adapters/out/memory"
	"github.com/victorinolavida/orders/internal/adapters/out/postgres"
	"github.com/victorinolavida/orders/internal/application/ports"
	matchingengine "github.com/victorinolavida/orders/internal/application/services/matching-engine"
	"github.com/victorinolavida/orders/internal/application/usecases/active_orders"
	"github.com/victorinolavida/orders/internal/application/usecases/cancel_order"
	"github.com/victorinolavida/orders/internal/application/usecases/create_order"
	"github.com/victorinolavida/orders/internal/application/usecases/get_market_depth"
	"github.com/victorinolavida/orders/internal/application/usecases/list_orders"
	notificationoutbox "github.com/victorinolavida/orders/internal/application/workers/notification_outbox"
	orderexpiration "github.com/victorinolavida/orders/internal/application/workers/order_expiration"
	"github.com/victorinolavida/orders/internal/domain"
	"github.com/victorinolavida/orders/internal/domainerrors"
	"github.com/victorinolavida/pkg/broker/memory"
)

// Schema is the Postgres schema owned by this module.
const Schema = "orders"

const expirationInterval = 10 * time.Second

// Order is the order representation exposed across module boundaries.
type Order struct {
	ID                string
	SecurityId        string
	Direction         string
	OrderType         string
	Price             string
	Yield             string
	Quantity          int64
	NominalValue      string
	AllocatedQuantity int64
	AllocationPtc     string
	AllocationStatus  string
	Fx                string
	Status            string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	ExpiresAt         time.Time
}

// MarketDepthLevel is one aggregated price level of the order book.
type MarketDepthLevel struct {
	Price        string
	NominalValue string
	Quantity     int64
	OrderCounts  int64
	Direction    string
}

// MarketDepth is the aggregated order book of a security. Both sides are nil
// when the security has no book yet.
type MarketDepth struct {
	Bids []MarketDepthLevel
	Asks []MarketDepthLevel
}

// CreateOrderCommand is the input of CreateOrder. An empty price or yield is
// calculated from the other one.
type CreateOrderCommand struct {
	TraderID   string
	SecurityID string
	Direction  string
	OrderType  string
	Price      string
	Yield      string
	Quantity   int64
	Expiration time.Duration
}

// ListOrdersQuery filters the orders of a trader. Empty fields are ignored.
type ListOrdersQuery struct {
	TraderID  string
	OrderIDs  []string
	Direction string
	Status    string
}

// ActiveOrdersQuery selects a trader's active orders for a security.
type ActiveOrdersQuery struct {
	TraderID   string
	SecurityID string
	Direction  string
}

// Deps are the resources and modules orders needs. The caller owns and closes
// the pool.
type Deps struct {
	Pool                  *pgxpool.Pool
	Live                  *memory.Bus
	AllowInternalCrossing bool
	Users                 UserProvider
	Securities            SecurityProvider
	Calculator            Calculator
	Notifications         NotificationReceiver
}

// Module is the in-process orders module.
type Module struct {
	createOrder    *create_order.Usecase
	cancelOrder    *cancel_order.Usecase
	activeOrders   *active_orders.Usecase
	listOrders     *list_orders.Usecase
	getMarketDepth *get_market_depth.Usecase
	expiration     *orderexpiration.OrderWorker
	outbox         *notificationoutbox.InProcess
}

// New wires the orders module on top of a pool bound to its schema, which must
// already be migrated.
func New(ctx context.Context, deps Deps) (*Module, error) {
	sequences, err := memoryadapter.LoadSequences(ctx, deps.Pool)
	if err != nil {
		return nil, err
	}
	depthCache := memoryadapter.NewMarketDepthCache()
	// The use cases accept a publisher but send every event through the outbox.
	var publisher ports.EventPublisher

	var crossing domain.InternalCrossingPolicy = domain.SameTraderCrossingPolicy{Action: domain.CrossingCancelTaker}
	if deps.AllowInternalCrossing {
		slog.Warn("internal crossing protection is disabled: a trader's orders can match each other")
		crossing = domain.AllowCrossingPolicy{}
	}

	orderRepo := postgres.NewOrderRepository(deps.Pool)
	tradeRepo := postgres.NewTradeRepository(deps.Pool)
	txManager := postgres.NewTxManager(deps.Pool)
	outbox := postgres.NewNotificationOutbox(sequences)
	engine := matchingengine.New(orderRepo, crossing)

	return &Module{
		createOrder:    create_order.New(orderRepo, tradeRepo, securityAdapter{deps.Securities}, userAdapter{deps.Users}, engine, txManager, publisher, calculatorAdapter{deps.Calculator}, outbox),
		cancelOrder:    cancel_order.New(orderRepo, publisher, txManager, outbox),
		activeOrders:   active_orders.New(orderRepo),
		listOrders:     list_orders.New(orderRepo),
		getMarketDepth: get_market_depth.New(orderRepo, depthCache),
		expiration:     orderexpiration.NewOrderWorker(orderRepo, txManager, publisher, expirationInterval, outbox),
		outbox:         notificationoutbox.NewInProcess(deps.Pool, deps.Notifications, deps.Live, depthCache),
	}, nil
}

// MarketDepthTopic is the bus topic with a security's order book updates.
func MarketDepthTopic(securityID string) string {
	return (&domain.MarketDepthEvent{SecurityID: securityID}).EventType()
}

// Start expires orders and delivers the outbox until ctx is cancelled.
func (m *Module) Start(ctx context.Context) error {
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		m.outbox.Run(ctx)
		return nil
	})
	g.Go(func() error {
		if err := m.expiration.Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
		return nil
	})
	return g.Wait()
}

// CreateOrder creates an order and matches it against the book.
func (m *Module) CreateOrder(ctx context.Context, command CreateOrderCommand) (Order, error) {
	traderID, err := uuid.Parse(command.TraderID)
	if err != nil {
		return Order{}, invalid("invalid trader_id")
	}
	securityID, err := uuid.Parse(command.SecurityID)
	if err != nil {
		return Order{}, invalid("invalid security_id")
	}
	price, err := parseScaled(command.Price)
	if err != nil {
		return Order{}, invalid("invalid price")
	}
	yield, err := parseScaled(command.Yield)
	if err != nil {
		return Order{}, invalid("invalid yield")
	}
	if command.Quantity <= 0 {
		return Order{}, mapError(domainerrors.ErrInvalidQuantity)
	}

	res, err := m.createOrder.Execute(ctx, create_order.Command{
		TraderID:   traderID,
		SecurityID: securityID,
		Direction:  command.Direction,
		OrderType:  command.OrderType,
		Price:      price,
		Yield:      yield,
		Quantity:   command.Quantity,
		ExpiresAt:  command.Expiration,
	})
	if err != nil {
		return Order{}, mapError(err)
	}
	return inUTC(Order(res)), nil
}

// CancelOrder cancels an active order owned by the trader.
func (m *Module) CancelOrder(ctx context.Context, traderID, orderID string) (Order, error) {
	trader, err := uuid.Parse(traderID)
	if err != nil {
		return Order{}, invalid("invalid trader_id")
	}
	order, err := uuid.Parse(orderID)
	if err != nil {
		return Order{}, invalid("invalid order_id")
	}
	res, err := m.cancelOrder.Execute(ctx, cancel_order.Command{OrderID: order, TraderID: trader})
	if err != nil {
		return Order{}, mapError(err)
	}
	return inUTC(Order(res)), nil
}

// ListOrders returns the orders of a trader.
func (m *Module) ListOrders(ctx context.Context, query ListOrdersQuery) ([]Order, error) {
	traderID, err := uuid.Parse(query.TraderID)
	if err != nil {
		return nil, invalid("invalid trader_id")
	}
	orderIDs := make([]uuid.UUID, 0, len(query.OrderIDs))
	for _, raw := range query.OrderIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, invalid("invalid order_id")
		}
		orderIDs = append(orderIDs, id)
	}
	if query.Direction != "" {
		if _, err := domain.NewDirection(query.Direction); err != nil {
			return nil, invalid("invalid direction")
		}
	}
	if query.Status != "" {
		if _, err := domain.NewOrderStatus(query.Status); err != nil {
			return nil, invalid("invalid status")
		}
	}

	res, err := m.listOrders.Execute(ctx, list_orders.Command{
		TraderID:  traderID,
		OrderIDs:  orderIDs,
		Direction: query.Direction,
		Status:    query.Status,
	})
	if err != nil {
		return nil, mapError(err)
	}
	orders := make([]Order, 0, len(res.Orders))
	for _, o := range res.Orders {
		orders = append(orders, inUTC(Order(o)))
	}
	return orders, nil
}

// ActiveOrders returns a trader's active orders for a security.
func (m *Module) ActiveOrders(ctx context.Context, query ActiveOrdersQuery) ([]Order, error) {
	traderID, err := uuid.Parse(query.TraderID)
	if err != nil {
		return nil, invalid("invalid trader_id")
	}
	securityID, err := uuid.Parse(query.SecurityID)
	if err != nil {
		return nil, invalid("invalid security_id")
	}
	if query.Direction != "" {
		if _, err := domain.NewDirection(query.Direction); err != nil {
			return nil, invalid("invalid direction")
		}
	}

	res, err := m.activeOrders.Execute(ctx, active_orders.Command{
		TraderID:   traderID,
		SecurityId: securityID,
		Direction:  query.Direction,
	})
	if err != nil {
		return nil, mapError(err)
	}
	orders := make([]Order, 0, len(res.Orders))
	for _, o := range res.Orders {
		orders = append(orders, inUTC(Order(o)))
	}
	return orders, nil
}

// MarketDepth returns the aggregated order book of a security.
func (m *Module) MarketDepth(ctx context.Context, securityID string) (MarketDepth, error) {
	id, err := uuid.Parse(securityID)
	if err != nil {
		return MarketDepth{}, invalid("invalid security_id")
	}
	res, err := m.getMarketDepth.Execute(ctx, get_market_depth.Command{SecurityID: id})
	if err != nil {
		return MarketDepth{}, mapError(err)
	}
	if res.MarketDepth == nil {
		return MarketDepth{}, nil
	}
	return MarketDepth{Bids: toLevels(res.MarketDepth.Bid), Asks: toLevels(res.MarketDepth.Ask)}, nil
}

func toLevels(sides []*domain.MarketDepthSide) []MarketDepthLevel {
	levels := make([]MarketDepthLevel, 0, len(sides))
	for _, side := range sides {
		if side == nil {
			continue
		}
		levels = append(levels, MarketDepthLevel{
			Price:        side.Price.String(),
			NominalValue: side.AggNominalValue.String(),
			Quantity:     side.AggQuantity.Value(),
			OrderCounts:  side.OrderCounts,
			Direction:    side.Direction.String(),
		})
	}
	return levels
}

// inUTC keeps API timestamps independent of the server's time zone.
func inUTC(order Order) Order {
	order.CreatedAt = order.CreatedAt.UTC()
	order.UpdatedAt = order.UpdatedAt.UTC()
	order.ExpiresAt = order.ExpiresAt.UTC()
	return order
}

func parseScaled(s string) (int64, error) {
	if s == "" {
		return 0, nil // absent
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return 0, err
	}
	return d.Mul(decimal.NewFromInt(int64(domain.DecimalScale))).IntPart(), nil
}
