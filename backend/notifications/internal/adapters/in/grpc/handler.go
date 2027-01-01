package grpc

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/application/ports"
	countunread "github.com/victorinolavida/notifications/internal/application/usecases/count_unread"
	listnotifications "github.com/victorinolavida/notifications/internal/application/usecases/list_notifications"
	markallread "github.com/victorinolavida/notifications/internal/application/usecases/mark_all_read"
	markread "github.com/victorinolavida/notifications/internal/application/usecases/mark_read"
	"github.com/victorinolavida/notifications/internal/domainerrors"
	pb "github.com/victorinolavida/proto/notification"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type NotificationGRPCHandler struct {
	pb.UnimplementedNotificationServiceServer
	list        *listnotifications.Usecase
	countUnread *countunread.Usecase
	markRead    *markread.Usecase
	markAllRead *markallread.Usecase
}

func NewNotificationGRPCHandler(
	list *listnotifications.Usecase,
	countUnread *countunread.Usecase,
	markRead *markread.Usecase,
	markAllRead *markallread.Usecase,
) *NotificationGRPCHandler {
	return &NotificationGRPCHandler{list: list, countUnread: countUnread, markRead: markRead, markAllRead: markAllRead}
}

func toGRPCError(err error) error {
	switch {
	case domainerrors.IsValidation(err):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domainerrors.ErrNotificationNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		// don't leak internal errors to the client
		slog.Error("notification request failed", slog.Any("error", err))
		return status.Error(codes.Internal, "internal error")
	}
}

// parseID returns the nil id for malformed values: the use cases reject it
// with the error of the field it belongs to.
func parseID(value string) uuid.UUID {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil
	}
	return id
}

func (h *NotificationGRPCHandler) List(ctx context.Context, req *pb.ListRequest) (*pb.ListResponse, error) {
	cmd := listnotifications.Command{
		UserID:     parseID(req.GetUserId()),
		UnreadOnly: req.GetUnreadOnly(),
		Limit:      int(req.GetLimit()),
	}
	if c := req.GetCursor(); c != nil {
		if c.GetCreatedAt().CheckValid() != nil {
			return nil, toGRPCError(domainerrors.ErrInvalidCursor)
		}
		cmd.After = &ports.Cursor{ID: parseID(c.GetId()), CreatedAt: c.GetCreatedAt().AsTime()}
	}
	result, err := h.list.Execute(ctx, cmd)
	if err != nil {
		return nil, toGRPCError(err)
	}
	response := &pb.ListResponse{Notifications: make([]*pb.Notification, 0, len(result.Notifications))}
	for _, n := range result.Notifications {
		item := &pb.Notification{
			Id:          n.ID.String(),
			EventType:   n.EventType,
			PayloadJson: string(n.Payload),
			CreatedAt:   timestamppb.New(n.CreatedAt),
		}
		if n.ReadAt != nil {
			item.ReadAt = timestamppb.New(*n.ReadAt)
		}
		response.Notifications = append(response.Notifications, item)
	}
	if next := result.Next; next != nil {
		response.NextCursor = &pb.Cursor{Id: next.ID.String(), CreatedAt: timestamppb.New(next.CreatedAt)}
	}
	return response, nil
}

func (h *NotificationGRPCHandler) UnreadCount(ctx context.Context, req *pb.UserRequest) (*pb.CountResponse, error) {
	count, err := h.countUnread.Execute(ctx, parseID(req.GetUserId()))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &pb.CountResponse{Count: count}, nil
}

func (h *NotificationGRPCHandler) MarkRead(ctx context.Context, req *pb.MarkReadRequest) (*pb.MarkReadResponse, error) {
	err := h.markRead.Execute(ctx, markread.Command{
		UserID:         parseID(req.GetUserId()),
		NotificationID: parseID(req.GetNotificationId()),
	})
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &pb.MarkReadResponse{}, nil
}

func (h *NotificationGRPCHandler) MarkAllRead(ctx context.Context, req *pb.UserRequest) (*pb.MarkAllReadResponse, error) {
	updated, err := h.markAllRead.Execute(ctx, parseID(req.GetUserId()))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return &pb.MarkAllReadResponse{Updated: updated}, nil
}
