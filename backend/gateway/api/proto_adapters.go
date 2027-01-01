package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	calculatorapi "github.com/victorinolavida/calculator/api"
	"github.com/victorinolavida/pkg/apperror"
	calculatorpb "github.com/victorinolavida/proto/calculator"
	notificationpb "github.com/victorinolavida/proto/notification"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
	notificationsapi "module/api"
)

// The calculator and notification handlers take a generated gRPC client. The
// adapters below satisfy those interfaces with plain function calls: nothing is
// serialized and no connection is opened.

type calculatorAdapter struct{ calculator *calculatorapi.Module }

var _ calculatorpb.CalculatorServiceClient = calculatorAdapter{}

func (a calculatorAdapter) Price(ctx context.Context, req *structpb.Struct, _ ...grpc.CallOption) (*structpb.Struct, error) {
	id, date, err := calculatorInput(req, true)
	if err != nil {
		return nil, err
	}
	yield, err := calculatorNumber(req, "yield")
	if err != nil {
		return nil, err
	}
	res, err := a.calculator.Price(ctx, calculatorapi.PriceRequest{SecurityID: id, SettlementDate: date, Yield: yield})
	if err != nil {
		return nil, calculatorError(err)
	}
	return structpb.NewStruct(map[string]any{
		"clean_price":      res.CleanPrice,
		"accrued_interest": res.AccruedInterest,
		"dirty_price":      res.DirtyPrice,
		"mxn_value":        res.MXNValue,
	})
}

func (a calculatorAdapter) Yield(ctx context.Context, req *structpb.Struct, _ ...grpc.CallOption) (*structpb.Struct, error) {
	id, date, err := calculatorInput(req, true)
	if err != nil {
		return nil, err
	}
	price, err := calculatorNumber(req, "clean_price")
	if err != nil {
		return nil, err
	}
	res, err := a.calculator.Yield(ctx, calculatorapi.YieldRequest{SecurityID: id, SettlementDate: date, CleanPrice: price})
	if err != nil {
		return nil, calculatorError(err)
	}
	return structpb.NewStruct(map[string]any{"yield": res})
}

func (a calculatorAdapter) Cashflows(ctx context.Context, req *structpb.Struct, _ ...grpc.CallOption) (*structpb.Struct, error) {
	id, date, err := calculatorInput(req, false)
	if err != nil {
		return nil, err
	}
	res, err := a.calculator.Cashflows(ctx, calculatorapi.CashflowRequest{SecurityID: id, SettlementDate: date})
	if err != nil {
		return nil, calculatorError(err)
	}
	flows := make([]any, 0, len(res))
	for _, flow := range res {
		flows = append(flows, map[string]any{"date": flow.Date.Format(time.RFC3339), "rate": flow.Amount.String()})
	}
	return structpb.NewStruct(map[string]any{"cashflows": flows})
}

func calculatorInput(req *structpb.Struct, requireDate bool) (string, time.Time, error) {
	id := req.GetFields()["security_id"].GetStringValue()
	if _, err := uuid.Parse(id); err != nil {
		return "", time.Time{}, apperror.New(apperror.InvalidArgument, "invalid security_id")
	}
	value := req.GetFields()["settlement_date"].GetStringValue()
	if value == "" && !requireDate {
		return id, time.Time{}, nil
	}
	date, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "", time.Time{}, apperror.New(apperror.InvalidArgument, "invalid settlement_date")
	}
	return id, date, nil
}

func calculatorNumber(req *structpb.Struct, key string) (string, error) {
	value := req.GetFields()[key].GetStringValue()
	if _, err := decimal.NewFromString(value); err != nil {
		return "", apperror.New(apperror.InvalidArgument, "invalid "+key)
	}
	return value, nil
}

// calculatorError treats the calculator's own errors as invalid input. Errors
// from the modules it depends on are already classified.
func calculatorError(err error) error {
	if _, ok := apperror.As(err); ok {
		return err
	}
	return apperror.Wrap(apperror.InvalidArgument, err.Error(), err)
}

type notificationAdapter struct{ notifications *notificationsapi.Module }

var _ notificationpb.NotificationServiceClient = notificationAdapter{}

func (a notificationAdapter) List(ctx context.Context, req *notificationpb.ListRequest, _ ...grpc.CallOption) (*notificationpb.ListResponse, error) {
	query := notificationsapi.ListQuery{UserID: req.GetUserId(), UnreadOnly: req.GetUnreadOnly(), Limit: int(req.GetLimit())}
	if c := req.GetCursor(); c != nil {
		query.Cursor = &notificationsapi.Cursor{ID: c.GetId()}
		if c.GetCreatedAt() != nil && c.GetCreatedAt().CheckValid() == nil {
			query.Cursor.CreatedAt = c.GetCreatedAt().AsTime()
		}
	}
	page, err := a.notifications.List(ctx, query)
	if err != nil {
		return nil, err
	}
	res := &notificationpb.ListResponse{Notifications: make([]*notificationpb.Notification, 0, len(page.Notifications))}
	for _, n := range page.Notifications {
		item := &notificationpb.Notification{Id: n.ID, EventType: n.EventType, PayloadJson: string(n.Payload), CreatedAt: timestamppb.New(n.CreatedAt)}
		if n.ReadAt != nil {
			item.ReadAt = timestamppb.New(*n.ReadAt)
		}
		res.Notifications = append(res.Notifications, item)
	}
	if page.Next != nil {
		res.NextCursor = &notificationpb.Cursor{Id: page.Next.ID, CreatedAt: timestamppb.New(page.Next.CreatedAt)}
	}
	return res, nil
}

func (a notificationAdapter) UnreadCount(ctx context.Context, req *notificationpb.UserRequest, _ ...grpc.CallOption) (*notificationpb.CountResponse, error) {
	count, err := a.notifications.UnreadCount(ctx, req.GetUserId())
	if err != nil {
		return nil, err
	}
	return &notificationpb.CountResponse{Count: count}, nil
}

func (a notificationAdapter) MarkRead(ctx context.Context, req *notificationpb.MarkReadRequest, _ ...grpc.CallOption) (*notificationpb.MarkReadResponse, error) {
	if err := a.notifications.MarkRead(ctx, req.GetUserId(), req.GetNotificationId()); err != nil {
		return nil, err
	}
	return &notificationpb.MarkReadResponse{}, nil
}

func (a notificationAdapter) MarkAllRead(ctx context.Context, req *notificationpb.UserRequest, _ ...grpc.CallOption) (*notificationpb.MarkAllReadResponse, error) {
	if err := a.notifications.MarkAllRead(ctx, req.GetUserId()); err != nil {
		return nil, err
	}
	return &notificationpb.MarkAllReadResponse{}, nil
}
