package notificationhandler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/victorinolavida/gateway/config"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	cfg "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/jwt"
)

type fakeService struct {
	user string
	id   string
	list dtos.ListNotificationsRequest
}

func (f *fakeService) List(_ context.Context, req dtos.ListNotificationsRequest) (dtos.ListNotificationsResponse, error) {
	f.user, f.list = req.UserID, req
	return dtos.ListNotificationsResponse{Notifications: []dtos.Notification{{ID: f.id, EventType: "order.created", Payload: []byte(`{"order":{"id":"order"}}`), CreatedAt: time.Now()}}}, nil
}
func (f *fakeService) CountUnread(_ context.Context, user string) (int64, error) {
	f.user = user
	return 1, nil
}
func (f *fakeService) MarkRead(_ context.Context, user, id string) error {
	f.user, f.id = user, id
	return nil
}
func (f *fakeService) MarkAllRead(_ context.Context, user string) error {
	f.user = user
	return nil
}
func (*fakeService) Close() error { return nil }

func TestAuthenticatedRoutesUseTokenIdentity(t *testing.T) {
	conf := &config.Config{Token: cfg.TokenConfig{Secret: "01234567890123456789012345678901", Issuer: "test", Audience: "test", TTL: time.Hour}, Cookie: cfg.CookieConfig{Name: "session"}}
	client := &fakeService{id: uuid.NewString()}
	h, err := New(conf, client, nil)
	if err != nil {
		t.Fatal(err)
	}
	user := uuid.NewString()
	token, err := h.token.(*jwt.TokenService).Issue(context.Background(), jwt.Claims{UserID: user})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/?unread=true&limit=5&cursor=next&user_id="+uuid.NewString(), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	h.Routes().ServeHTTP(res, req)
	if res.Code != http.StatusOK || client.user != user {
		t.Fatalf("identity or status: %d %s", res.Code, client.user)
	}
	if want := (dtos.ListNotificationsRequest{UserID: user, UnreadOnly: true, Limit: 5, Cursor: "next"}); client.list != want {
		t.Fatalf("got %+v, want %+v", client.list, want)
	}
	var body struct {
		Notifications []struct {
			Payload map[string]any `json:"payload"`
		} `json:"notifications"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || len(body.Notifications) != 1 || body.Notifications[0].Payload["order"] == nil {
		t.Fatalf("invalid JSON response: %s %v", res.Body.String(), err)
	}
	res = httptest.NewRecorder()
	h.Routes().ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/unread-count", nil))
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status %d", res.Code)
	}
}
