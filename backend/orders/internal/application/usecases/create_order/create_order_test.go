package create_order

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/victorinolavida/orders/internal/application/mocks"
	"github.com/victorinolavida/orders/internal/application/ports"
	matchingengine "github.com/victorinolavida/orders/internal/application/services/matching-engine"
	"github.com/victorinolavida/orders/internal/domain"
	"github.com/victorinolavida/orders/internal/domainerrors"
)

type userStub struct{ ports.UserService }

func (userStub) GetByID(context.Context, uuid.UUID) (*ports.UserInfo, error) {
	return &ports.UserInfo{}, nil
}

type securityStub struct {
	ports.SecurityService
	nominal domain.Decimal
}

func (s securityStub) GetByID(context.Context, uuid.UUID) (*ports.SecurityInfo, error) {
	return &ports.SecurityInfo{NominalValue: s.nominal, Fx: domain.DecimalScale}, nil
}

type txStub struct{}

func (txStub) WithTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }
func (txStub) Lock(context.Context, string) error                               { return nil }

type outboxStub struct{ reasons map[string]string }

func (o *outboxStub) EnqueueOrder(_ context.Context, eventType string, _ *domain.Order, reason string) error {
	o.reasons[eventType] = reason
	return nil
}

func (*outboxStub) EnqueueMarketDepth(context.Context, *domain.MarketDepthEvent) error { return nil }

func TestExecuteDescribesInvalidQuantity(t *testing.T) {
	for _, tc := range []struct {
		name     string
		quantity int64
		nominal  domain.Decimal
		want     error
	}{
		{"zero", 0, domain.DecimalScale, domainerrors.ErrInvalidQuantity},
		{"negative", -5, domain.DecimalScale, domainerrors.ErrInvalidQuantity},
		{"over the limit", int64(domain.MaxQty) + 1, 1, domainerrors.ErrQtyTooLarge},
		{"nominal value overflow", int64(domain.MaxQty), 100 * domain.DecimalScale, domainerrors.ErrQtyTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := Usecase{userSvc: userStub{}, securitySvc: securityStub{nominal: tc.nominal}}
			_, err := u.Execute(t.Context(), Command{TraderID: uuid.New(), SecurityID: uuid.New(), Direction: "bid", OrderType: "market", Quantity: tc.quantity})
			require.ErrorIs(t, err, tc.want)
		})
	}
}

func TestExecuteNotifiesDiscardReason(t *testing.T) {
	trader, security := uuid.New(), uuid.New()
	ownAsk, err := domain.NewOrder(trader, security, "ask", "limit", 10, 100, 10, 100, 1, 1)
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		book []*domain.Order
		want string
	}{
		{"internal crossing", []*domain.Order{ownAsk}, "internal_crossing"},
		{"empty book", []*domain.Order{}, "insufficient_liquidity"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := mocks.NewMockOrderRepo()
			repo.On("Save", mock.Anything, mock.Anything).Return(nil)
			repo.On("UpdateBulk", mock.Anything, mock.Anything).Return(nil)
			repo.On("GetOrdersToTrade", mock.Anything, mock.Anything).Return(tc.book, nil)
			repo.On("GetMarketDepth", mock.Anything, mock.Anything).Return(nil, nil)
			engine := matchingengine.New(repo, domain.SameTraderCrossingPolicy{Action: domain.CrossingCancelTaker})
			outbox := &outboxStub{reasons: map[string]string{}}
			u := New(repo, nil, securityStub{nominal: domain.DecimalScale}, userStub{}, engine, txStub{}, nil, nil, outbox)

			res, err := u.Execute(t.Context(), Command{TraderID: trader, SecurityID: security, Direction: "bid", OrderType: "market", Quantity: 10})
			require.NoError(t, err)
			require.Equal(t, "killed", res.Status)
			require.Equal(t, map[string]string{"order.created": "", "order.discarded": tc.want}, outbox.reasons)
		})
	}
}
