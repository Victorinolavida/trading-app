package api

import (
	"context"
	"strconv"
	"time"

	usersapi "github.com/victorinolavida/auth/api"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	ordersapi "github.com/victorinolavida/orders/api"
	grpcclient "github.com/victorinolavida/pkg/grpc_client"
	"github.com/victorinolavida/pkg/requestmeta"
	securitiesapi "github.com/victorinolavida/securities/api"
)

// authAdapter implements the gateway auth port with the users module.
type authAdapter struct{ users *usersapi.Module }

var _ ports.AuthService = authAdapter{}

// withMeta passes on the request details that the handlers attach for gRPC.
func withMeta(ctx context.Context) context.Context {
	ctx = requestmeta.WithClientIP(ctx, grpcclient.ClientIPFromContext(ctx))
	ctx = requestmeta.WithUserAgent(ctx, grpcclient.UserAgentFromContext(ctx))
	return requestmeta.WithUserID(ctx, grpcclient.UserIDFromContext(ctx))
}

func (a authAdapter) Login(ctx context.Context, req dtos.LoginRequest) (dtos.AuthUserResponse, error) {
	res, err := a.users.Login(withMeta(ctx), req.Email, req.Password)
	if err != nil {
		return dtos.AuthUserResponse{}, err
	}
	return dtos.AuthUserResponse(res), nil
}

func (a authAdapter) Register(ctx context.Context, req dtos.RegisterRequest) (dtos.AuthUserResponse, error) {
	res, err := a.users.Register(withMeta(ctx), usersapi.RegisterCommand(req))
	if err != nil {
		return dtos.AuthUserResponse{}, err
	}
	return dtos.AuthUserResponse(res), nil
}

func (a authAdapter) Whoami(ctx context.Context, req dtos.WhoamiUserRequest) (dtos.WhoamiUserResponse, error) {
	user, err := a.users.Whoami(withMeta(ctx), req.UserID)
	if err != nil {
		return dtos.WhoamiUserResponse{}, err
	}
	return dtos.WhoamiUserResponse{
		UserID:         user.ID,
		FirstName:      user.FirstName,
		LastName:       user.LastName,
		Email:          user.Email,
		SessionVersion: user.SessionVersion,
	}, nil
}

func (a authAdapter) RequestPasswordReset(ctx context.Context, email string) error {
	return a.users.RequestPasswordReset(withMeta(ctx), email)
}

func (a authAdapter) ConfirmPasswordReset(ctx context.Context, token, password string) error {
	return a.users.ConfirmPasswordReset(withMeta(ctx), token, password)
}

// securityAdapter implements the gateway securities port with the securities
// module.
type securityAdapter struct{ securities *securitiesapi.Module }

var _ ports.SecurityService = securityAdapter{}

func (a securityAdapter) GetSecuritiesByParams(ctx context.Context, req dtos.ListSecuritiesRequest) (dtos.ListSecuritiesResponse, error) {
	list, err := a.securities.List(ctx, toFilter(req))
	if err != nil {
		return dtos.ListSecuritiesResponse{}, err
	}
	return toSecurityList(list), nil
}

func (a securityAdapter) GetByParams(ctx context.Context, req dtos.ListSecuritiesRequest) (dtos.Security, error) {
	security, err := a.securities.Get(ctx, toFilter(req))
	if err != nil {
		return dtos.Security{}, err
	}
	return toSecurity(security), nil
}

func (a securityAdapter) GetEnableSecurities(ctx context.Context) (dtos.ListSecuritiesResponse, error) {
	list, err := a.securities.ListEnabled(ctx)
	if err != nil {
		return dtos.ListSecuritiesResponse{}, err
	}
	return toSecurityList(list), nil
}

func (securityAdapter) Close() error { return nil }

// toFilter uses the first value of the repeated filters, and ignores dates that
// do not parse, like the gRPC adapter does.
func toFilter(req dtos.ListSecuritiesRequest) securitiesapi.Filter {
	query := req.Query
	if query == "" {
		query = req.Q
	}
	return securitiesapi.Filter{
		ID:             firstOr(req.Ids, req.Id),
		Isin:           firstOr(req.Isins, req.Isin),
		Name:           req.Name,
		Query:          query,
		Serie:          firstOr(req.Series, req.Serie),
		SecurityType:   firstOr(req.SecurityTypes, req.SecurityType),
		IssueAfter:     parseDate(req.IssueAfter),
		IssueBefore:    parseDate(req.IssueBefore),
		MaturityAfter:  parseDate(req.MaturityAfter),
		MaturityBefore: parseDate(req.MaturityBefore),
	}
}

func firstOr(values []string, fallback string) string {
	if len(values) > 0 {
		return values[0]
	}
	return fallback
}

func parseDate(value string) time.Time {
	for _, layout := range []string{time.RFC3339, time.DateOnly} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func toSecurityList(list []securitiesapi.Security) dtos.ListSecuritiesResponse {
	securities := make([]dtos.Security, 0, len(list))
	for _, s := range list {
		securities = append(securities, toSecurity(s))
	}
	return dtos.ListSecuritiesResponse{Securities: securities}
}

func toSecurity(s securitiesapi.Security) dtos.Security {
	nominal, _ := strconv.ParseFloat(s.NominalValue, 64)
	fx, _ := strconv.ParseFloat(s.Fx, 64)
	return dtos.Security{
		ID:           s.ID,
		Isin:         s.Isin,
		Name:         s.Name,
		SecurityType: s.Type,
		Serie:        s.Serie,
		IssueDate:    s.IssueDate,
		MaturityDate: s.MaturityDate,
		NominalValue: nominal,
		Currency:     s.Currency,
		Fx:           fx,
		Enable:       s.Enable,
	}
}

// ordersAdapter implements the gateway orders port with the orders module.
type ordersAdapter struct{ orders *ordersapi.Module }

var _ ports.OrdersService = ordersAdapter{}

func (a ordersAdapter) CreateOrder(ctx context.Context, req dtos.CreateOrderRequest) (dtos.OrderResponse, error) {
	order, err := a.orders.CreateOrder(ctx, ordersapi.CreateOrderCommand{
		TraderID:   req.TraderID,
		SecurityID: req.SecurityID,
		Direction:  req.Direction,
		OrderType:  req.OrderType,
		Price:      valueOrEmpty(req.Price),
		Yield:      valueOrEmpty(req.Yield),
		Quantity:   req.Quantity,
		Expiration: req.Expiration.Value(),
	})
	if err != nil {
		return dtos.OrderResponse{}, err
	}
	return toOrder(order), nil
}

func (a ordersAdapter) CancelOrder(ctx context.Context, req dtos.CancelOrderRequest) (dtos.OrderResponse, error) {
	order, err := a.orders.CancelOrder(ctx, req.TraderID, req.OrderID)
	if err != nil {
		return dtos.OrderResponse{}, err
	}
	return toOrder(order), nil
}

func (a ordersAdapter) ListOrders(ctx context.Context, req dtos.ListOrdersRequest) (dtos.ListOrdersResponse, error) {
	orders, err := a.orders.ListOrders(ctx, ordersapi.ListOrdersQuery(req))
	if err != nil {
		return dtos.ListOrdersResponse{}, err
	}
	return dtos.ListOrdersResponse{Orders: toOrders(orders)}, nil
}

func (a ordersAdapter) GetActiveOrders(ctx context.Context, req dtos.GetActiveOrdersRequest) (dtos.GetActiveOrdersResponse, error) {
	orders, err := a.orders.ActiveOrders(ctx, ordersapi.ActiveOrdersQuery{
		TraderID:   req.TraderID,
		SecurityID: req.SecurityID,
		Direction:  req.Direction,
	})
	if err != nil {
		return dtos.GetActiveOrdersResponse{}, err
	}
	return dtos.GetActiveOrdersResponse{Orders: toOrders(orders)}, nil
}

func (a ordersAdapter) GetMarketDepth(ctx context.Context, req dtos.GetMarketDepthRequest) (dtos.MarketDepthResponse, error) {
	depth, err := a.orders.MarketDepth(ctx, req.SecurityID)
	if err != nil {
		return dtos.MarketDepthResponse{}, err
	}
	return dtos.MarketDepthResponse{Bids: toLevels(depth.Bids), Asks: toLevels(depth.Asks)}, nil
}

func (ordersAdapter) Close() error { return nil }

func toOrders(list []ordersapi.Order) []dtos.OrderResponse {
	orders := make([]dtos.OrderResponse, 0, len(list))
	for _, o := range list {
		orders = append(orders, toOrder(o))
	}
	return orders
}

func toOrder(o ordersapi.Order) dtos.OrderResponse {
	return dtos.OrderResponse{
		ID:                o.ID,
		SecurityID:        o.SecurityId,
		Direction:         o.Direction,
		OrderType:         o.OrderType,
		Price:             optional(o.Price),
		Yield:             optional(o.Yield),
		Quantity:          o.Quantity,
		NominalValue:      o.NominalValue,
		AllocatedQuantity: o.AllocatedQuantity,
		AllocationPtc:     o.AllocationPtc,
		AllocationStatus:  o.AllocationStatus,
		Fx:                o.Fx,
		Status:            o.Status,
		CreatedAt:         o.CreatedAt,
		UpdatedAt:         o.UpdatedAt,
		ExpiresAt:         o.ExpiresAt,
	}
}

// toLevels keeps nil, which the API uses for a security without a book.
func toLevels(list []ordersapi.MarketDepthLevel) []*dtos.MarketDepthLevel {
	if list == nil {
		return nil
	}
	levels := make([]*dtos.MarketDepthLevel, 0, len(list))
	for _, l := range list {
		level := dtos.MarketDepthLevel(l)
		levels = append(levels, &level)
	}
	return levels
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
