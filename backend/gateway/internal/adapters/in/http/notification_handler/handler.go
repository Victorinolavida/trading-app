package notificationhandler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/victorinolavida/gateway/config"
	auth "github.com/victorinolavida/gateway/internal/adapters/in/http/middleware/auth_middleware"
	"github.com/victorinolavida/gateway/internal/adapters/in/http/response"
	"github.com/victorinolavida/gateway/internal/adapters/in/http/stream"
	"github.com/victorinolavida/gateway/internal/application/dtos"
	"github.com/victorinolavida/gateway/internal/application/ports"
	"github.com/victorinolavida/pkg/broker/memory"
	"github.com/victorinolavida/pkg/broker/rabbitmq"
	"github.com/victorinolavida/pkg/jwt"
)

type Handler struct {
	conf    *config.Config
	service ports.NotificationService
	token   ports.TokenVerifier
	rabbit  *rabbitmq.Client

	subscribe func(userID string) *memory.Subscription
}

func (h *Handler) SetTokenVerifier(v ports.TokenVerifier) { h.token = v }

// UseInProcessSignals streams live signals from an in-process subscription
// instead of RabbitMQ.
func (h *Handler) UseInProcessSignals(subscribe func(userID string) *memory.Subscription) {
	h.subscribe = subscribe
}

func New(conf *config.Config, service ports.NotificationService, rabbit *rabbitmq.Client) (*Handler, error) {
	token, err := jwt.NewService(conf.Token)
	if err != nil {
		return nil, err
	}
	return &Handler{conf: conf, service: service, token: token, rabbit: rabbit}, nil
}
func (*Handler) BasePath() string { return "/notifications" }
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(auth.AuthMiddleware(h.token, &h.conf.Cookie))
	r.Get("/", h.list)
	r.Get("/unread-count", h.count)
	r.Post("/read-all", h.readAll)
	r.Get("/stream", h.stream)
	r.Patch("/{id}/read", h.markRead)
	return r
}
func identity(w http.ResponseWriter, r *http.Request) (string, bool) {
	claims, err := auth.GetClaims(r.Context())
	if err != nil {
		response.RenderUnauthorized(w)
		return "", false
	}
	id, err := uuid.Parse(claims.UserID)
	if err != nil || id == uuid.Nil {
		response.RenderUnauthorized(w)
		return "", false
	}
	return id.String(), true
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	user, ok := identity(w, r)
	if !ok {
		return
	}
	req := dtos.ListNotificationsRequest{UserID: user, Cursor: r.URL.Query().Get("cursor")}
	if v := r.URL.Query().Get("unread"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			response.RenderBadRequest(w, "invalid unread filter")
			return
		}
		req.UnreadOnly = b
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 1 || n > 100 {
			response.RenderBadRequest(w, "invalid limit")
			return
		}
		req.Limit = int32(n)
	}
	result, err := h.service.List(r.Context(), req)
	if err != nil {
		response.RenderGRPCError(w, r, err)
		return
	}
	response.RenderJson(w, result, http.StatusOK)
}
func (h *Handler) count(w http.ResponseWriter, r *http.Request) {
	user, ok := identity(w, r)
	if !ok {
		return
	}
	count, err := h.service.CountUnread(r.Context(), user)
	if err != nil {
		response.RenderGRPCError(w, r, err)
		return
	}
	response.RenderJson(w, map[string]int64{"count": count}, http.StatusOK)
}
func (h *Handler) readAll(w http.ResponseWriter, r *http.Request) {
	user, ok := identity(w, r)
	if !ok {
		return
	}
	if err := h.service.MarkAllRead(r.Context(), user); err != nil {
		response.RenderGRPCError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *Handler) markRead(w http.ResponseWriter, r *http.Request) {
	user, ok := identity(w, r)
	if !ok {
		return
	}
	if err := h.service.MarkRead(r.Context(), user, chi.URLParam(r, "id")); err != nil {
		response.RenderGRPCError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	user, ok := identity(w, r)
	if !ok {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		if rw, yes := w.(*response.RequestWriter); yes {
			flusher, ok = rw.ResponseWriter.(http.Flusher)
		}
	}
	if !ok {
		response.RenderError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	// Only one of the two channels is used; the nil one never receives.
	var signals <-chan []byte
	var msgs <-chan amqp.Delivery
	if h.subscribe != nil {
		subscription := h.subscribe(user)
		defer subscription.Close()
		signals = subscription.Messages()
	} else {
		if h.rabbit == nil || !h.rabbit.IsReady() {
			response.RenderError(w, http.StatusServiceUnavailable, "notification stream unavailable")
			return
		}
		ch, err := h.rabbit.Channel()
		if err != nil {
			response.RenderError(w, http.StatusServiceUnavailable, "notification stream unavailable")
			return
		}
		defer ch.Close()
		if err := ch.ExchangeDeclare("notifications.live", "topic", true, false, false, false, nil); err != nil {
			response.RenderError(w, http.StatusServiceUnavailable, "notification stream unavailable")
			return
		}
		q, err := ch.QueueDeclare("", false, true, true, false, amqp.Table{"x-max-length": int32(1)})
		if err != nil {
			response.RenderError(w, http.StatusServiceUnavailable, "notification stream unavailable")
			return
		}
		if err := ch.QueueBind(q.Name, user, "notifications.live", false, nil); err != nil {
			response.RenderError(w, http.StatusServiceUnavailable, "notification stream unavailable")
			return
		}
		msgs, err = ch.Consume(q.Name, "", true, false, false, false, nil)
		if err != nil {
			response.RenderError(w, http.StatusServiceUnavailable, "notification stream unavailable")
			return
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-stream.Done(r.Context()):
			return
		case body := <-signals:
			// The body is the same JSON object the clients receive.
			if _, err := fmt.Fprintf(w, "event: notifications.changed\ndata: %s\n\n", body); err != nil {
				return
			}
			flusher.Flush()
		case msg, ok := <-msgs:
			if !ok {
				return
			}
			var signal struct {
				ID        string `json:"id"`
				EventType string `json:"event_type"`
				Reason    string `json:"reason,omitempty"`
			}
			if err := json.Unmarshal(msg.Body, &signal); err != nil {
				continue
			}
			data, err := json.Marshal(signal)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: notifications.changed\ndata: %s\n\n", data); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
