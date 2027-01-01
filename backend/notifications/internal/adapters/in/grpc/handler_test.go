package grpc

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/notifications/internal/application/ports"
	countunread "github.com/victorinolavida/notifications/internal/application/usecases/count_unread"
	listnotifications "github.com/victorinolavida/notifications/internal/application/usecases/list_notifications"
	markallread "github.com/victorinolavida/notifications/internal/application/usecases/mark_all_read"
	markread "github.com/victorinolavida/notifications/internal/application/usecases/mark_read"
	"github.com/victorinolavida/notifications/internal/domain"
	pb "github.com/victorinolavida/proto/notification"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type stubRepo struct {
	items  []*domain.Notification
	filter ports.ListFilter
	user   uuid.UUID
	found  bool
	err    error
}

func (*stubRepo) Save(context.Context, *domain.Notification) (bool, error) { return true, nil }
func (s *stubRepo) List(_ context.Context, filter ports.ListFilter) ([]*domain.Notification, error) {
	s.filter = filter
	return s.items, s.err
}
func (s *stubRepo) CountUnread(context.Context, uuid.UUID) (int64, error) { return 3, s.err }
func (s *stubRepo) MarkRead(_ context.Context, user, _ uuid.UUID) (bool, error) {
	s.user = user
	return s.found, s.err
}
func (s *stubRepo) MarkAllRead(context.Context, uuid.UUID) (int64, error) { return 2, s.err }

func newHandler(repo *stubRepo) *NotificationGRPCHandler {
	return NewNotificationGRPCHandler(listnotifications.New(repo), countunread.New(repo), markread.New(repo), markallread.New(repo))
}

func TestListPaginationAndIdentity(t *testing.T) {
	user := uuid.New()
	repo := &stubRepo{}
	for range 2 {
		n, err := domain.NewNotification(user, uuid.New(), "order.created", []byte(`{}`), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		repo.items = append(repo.items, n)
	}
	res, err := newHandler(repo).List(context.Background(), &pb.ListRequest{UserId: user.String(), Limit: 1})
	if err != nil || len(res.GetNotifications()) != 1 || res.GetNextCursor().GetId() != repo.items[0].ID().String() || repo.filter.UserID != user {
		t.Fatalf("unexpected result: %v %v", res, err)
	}
	// The cursor of one page is the start of the next.
	_, err = newHandler(repo).List(context.Background(), &pb.ListRequest{UserId: user.String(), Cursor: res.NextCursor})
	if after := repo.filter.After; err != nil || after == nil || after.ID != repo.items[0].ID() || !after.CreatedAt.Equal(repo.items[0].CreatedAt()) {
		t.Fatalf("cursor did not round trip: %+v %v", after, err)
	}
}

func TestErrorCodes(t *testing.T) {
	user, id := uuid.NewString(), uuid.NewString()
	for _, tc := range []struct {
		name string
		repo stubRepo
		call func(*NotificationGRPCHandler) error
		want codes.Code
	}{
		{"list, bad user", stubRepo{}, func(h *NotificationGRPCHandler) error {
			_, err := h.List(t.Context(), &pb.ListRequest{UserId: "bad"})
			return err
		}, codes.InvalidArgument},
		{"list, bad limit", stubRepo{}, func(h *NotificationGRPCHandler) error {
			_, err := h.List(t.Context(), &pb.ListRequest{UserId: user, Limit: 101})
			return err
		}, codes.InvalidArgument},
		{"list, empty cursor", stubRepo{}, func(h *NotificationGRPCHandler) error {
			_, err := h.List(t.Context(), &pb.ListRequest{UserId: user, Cursor: &pb.Cursor{}})
			return err
		}, codes.InvalidArgument},
		{"count, database down", stubRepo{err: errors.New("secret detail")}, func(h *NotificationGRPCHandler) error {
			_, err := h.UnreadCount(t.Context(), &pb.UserRequest{UserId: user})
			return err
		}, codes.Internal},
		{"mark read, bad id", stubRepo{found: true}, func(h *NotificationGRPCHandler) error {
			_, err := h.MarkRead(t.Context(), &pb.MarkReadRequest{UserId: user, NotificationId: "bad"})
			return err
		}, codes.InvalidArgument},
		{"mark read, another user's", stubRepo{}, func(h *NotificationGRPCHandler) error {
			_, err := h.MarkRead(t.Context(), &pb.MarkReadRequest{UserId: user, NotificationId: id})
			return err
		}, codes.NotFound},
		{"mark all read, no user", stubRepo{}, func(h *NotificationGRPCHandler) error {
			_, err := h.MarkAllRead(t.Context(), &pb.UserRequest{})
			return err
		}, codes.InvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call(newHandler(&tc.repo))
			if status.Code(err) != tc.want || strings.Contains(err.Error(), "secret") {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}
