package notificationservice

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	pkgconfig "github.com/victorinolavida/pkg/config"
	grpcclient "github.com/victorinolavida/pkg/grpc_client"
	notificationpb "github.com/victorinolavida/proto/notification"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

const maxCursorLength = 1024

type NotificationService struct {
	client notificationpb.NotificationServiceClient
	grpc   *grpcclient.GRPCClient
}

var _ ports.NotificationService = (*NotificationService)(nil)

func NewNotificationService(conf pkgconfig.GRPCClient) (*NotificationService, error) {
	grpcClient, err := grpcclient.NewGRPCClient(conf)
	if err != nil {
		return nil, err
	}
	return &NotificationService{
		grpc:   grpcClient,
		client: notificationpb.NewNotificationServiceClient(grpcClient.Client),
	}, nil
}

func (serv *NotificationService) Close() error {
	return serv.grpc.Close()
}

func (serv *NotificationService) List(ctx context.Context, req dtos.ListNotificationsRequest) (dtos.ListNotificationsResponse, error) {
	cursor, err := decodeCursor(req.Cursor)
	if err != nil {
		return dtos.ListNotificationsResponse{}, err
	}
	result, err := serv.client.List(ctx, &notificationpb.ListRequest{
		UserId:     req.UserID,
		UnreadOnly: req.UnreadOnly,
		Limit:      req.Limit,
		Cursor:     cursor,
	})
	if err != nil {
		return dtos.ListNotificationsResponse{}, err
	}
	resp := dtos.ListNotificationsResponse{Notifications: make([]dtos.Notification, 0, len(result.GetNotifications()))}
	for _, n := range result.GetNotifications() {
		payload := json.RawMessage(n.GetPayloadJson())
		if !json.Valid(payload) || !n.GetCreatedAt().IsValid() {
			return dtos.ListNotificationsResponse{}, status.Errorf(codes.Internal, "invalid stored notification %s", n.GetId())
		}
		item := dtos.Notification{ID: n.GetId(), EventType: n.GetEventType(), Payload: payload, CreatedAt: n.GetCreatedAt().AsTime()}
		if n.ReadAt != nil {
			readAt := n.ReadAt.AsTime()
			item.ReadAt = &readAt
		}
		resp.Notifications = append(resp.Notifications, item)
	}
	if resp.NextCursor, err = encodeCursor(result.GetNextCursor()); err != nil {
		return dtos.ListNotificationsResponse{}, err
	}
	return resp, nil
}

func (serv *NotificationService) CountUnread(ctx context.Context, userID string) (int64, error) {
	result, err := serv.client.UnreadCount(ctx, &notificationpb.UserRequest{UserId: userID})
	return result.GetCount(), err
}

func (serv *NotificationService) MarkRead(ctx context.Context, userID, notificationID string) error {
	_, err := serv.client.MarkRead(ctx, &notificationpb.MarkReadRequest{UserId: userID, NotificationId: notificationID})
	return err
}

func (serv *NotificationService) MarkAllRead(ctx context.Context, userID string) error {
	_, err := serv.client.MarkAllRead(ctx, &notificationpb.UserRequest{UserId: userID})
	return err
}

// The cursor is opaque to API clients: the message of the service as JSON, in
// base64.
func decodeCursor(value string) (*notificationpb.Cursor, error) {
	if value == "" {
		return nil, nil
	}
	invalid := status.Error(codes.InvalidArgument, "invalid cursor")
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) > maxCursorLength {
		return nil, invalid
	}
	cursor := &notificationpb.Cursor{}
	if err := protojson.Unmarshal(raw, cursor); err != nil {
		return nil, invalid
	}
	return cursor, nil
}

func encodeCursor(cursor *notificationpb.Cursor) (*string, error) {
	if cursor == nil {
		return nil, nil
	}
	raw, err := protojson.Marshal(cursor)
	if err != nil {
		return nil, fmt.Errorf("encode cursor: %w", err)
	}
	value := base64.RawURLEncoding.EncodeToString(raw)
	return &value, nil
}
