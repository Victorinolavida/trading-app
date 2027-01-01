package notificationservice

import (
	"context"
	"testing"

	"github.com/victorinolavida/gateway/internal/application/dtos"
	notificationpb "github.com/victorinolavida/proto/notification"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeClient struct {
	notificationpb.NotificationServiceClient
	request  *notificationpb.ListRequest
	response *notificationpb.ListResponse
}

func (f *fakeClient) List(_ context.Context, req *notificationpb.ListRequest, _ ...grpc.CallOption) (*notificationpb.ListResponse, error) {
	f.request = req
	return f.response, nil
}

func TestListCursorRoundTrip(t *testing.T) {
	now := timestamppb.Now()
	cursor := &notificationpb.Cursor{Id: "last", CreatedAt: now}
	client := &fakeClient{response: &notificationpb.ListResponse{
		Notifications: []*notificationpb.Notification{{Id: "last", EventType: "order.created", PayloadJson: `{"a":1}`, CreatedAt: now}},
		NextCursor:    cursor,
	}}
	serv := &NotificationService{client: client}
	page, err := serv.List(t.Context(), dtos.ListNotificationsRequest{UserID: "user"})
	if err != nil || page.NextCursor == nil || client.request.Cursor != nil {
		t.Fatalf("first page %+v: %v", page, err)
	}
	if n := page.Notifications[0]; n.ID != "last" || n.ReadAt != nil || string(n.Payload) != `{"a":1}` || !n.CreatedAt.Equal(now.AsTime()) {
		t.Fatalf("notification %+v", n)
	}
	client.response = &notificationpb.ListResponse{}
	page, err = serv.List(t.Context(), dtos.ListNotificationsRequest{UserID: "user", Cursor: *page.NextCursor})
	if err != nil || page.NextCursor != nil || page.Notifications == nil || !proto.Equal(client.request.Cursor, cursor) {
		t.Fatalf("last page %+v with cursor %v: %v", page, client.request.Cursor, err)
	}
}

func TestListRejectsInvalidData(t *testing.T) {
	for _, cursor := range []string{"!", "bm9wZQ"} {
		client := &fakeClient{}
		_, err := (&NotificationService{client: client}).List(t.Context(), dtos.ListNotificationsRequest{Cursor: cursor})
		if status.Code(err) != codes.InvalidArgument || client.request != nil {
			t.Fatalf("cursor %q: %v", cursor, err)
		}
	}
	client := &fakeClient{response: &notificationpb.ListResponse{Notifications: []*notificationpb.Notification{{PayloadJson: "{", CreatedAt: timestamppb.Now()}}}}
	if _, err := (&NotificationService{client: client}).List(t.Context(), dtos.ListNotificationsRequest{}); status.Code(err) != codes.Internal {
		t.Fatalf("invalid payload: %v", err)
	}
}
