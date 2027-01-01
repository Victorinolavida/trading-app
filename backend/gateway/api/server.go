// Package api lets another binary run the gateway on top of in-process modules
// instead of gRPC services.
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	usersapi "github.com/victorinolavida/auth/api"
	calculatorapi "github.com/victorinolavida/calculator/api"
	"github.com/victorinolavida/gateway/config"
	authhandler "github.com/victorinolavida/gateway/internal/adapters/in/http/auth_handler"
	calculatorhandler "github.com/victorinolavida/gateway/internal/adapters/in/http/calculator_handler"
	"github.com/victorinolavida/gateway/internal/adapters/in/http/module"
	notificationhandler "github.com/victorinolavida/gateway/internal/adapters/in/http/notification_handler"
	ordershandler "github.com/victorinolavida/gateway/internal/adapters/in/http/orders_handler"
	"github.com/victorinolavida/gateway/internal/adapters/in/http/response"
	securityhandler "github.com/victorinolavida/gateway/internal/adapters/in/http/security_handler"
	httpserver "github.com/victorinolavida/gateway/internal/adapters/in/http/server"
	"github.com/victorinolavida/gateway/internal/application/session"
	notificationsapi "github.com/victorinolavida/notifications/api"
	ordersapi "github.com/victorinolavida/orders/api"
	"github.com/victorinolavida/pkg/broker/memory"
	"github.com/victorinolavida/pkg/jwt"
	securitiesapi "github.com/victorinolavida/securities/api"
)

const (
	apiPrefix       = "/api/v0"
	shutdownTimeout = 5 * time.Second
	// streamBuffer is how many updates wait for a slow client before the oldest
	// are dropped. Every order book update has the whole book, and clients reload
	// their notifications on any signal, so only the latest one matters.
	streamBuffer = 16
)

// Deps are the modules the gateway exposes and the bus with their live updates.
type Deps struct {
	Users         *usersapi.Module
	Securities    *securitiesapi.Module
	Orders        *ordersapi.Module
	Calculator    *calculatorapi.Module
	Notifications *notificationsapi.Module
	Live          *memory.Bus
}

// Server is the HTTP entrypoint of the modular monolith.
type Server struct {
	http httpserver.ServerInterface
}

// New mounts every HTTP handler on top of the in-process modules.
func New(conf config.Config, deps Deps) (*Server, error) {
	if err := conf.Validate(); err != nil {
		return nil, err
	}
	if conf.Cookie.TTL > conf.Token.TTL {
		slog.Warn("cookie ttl outlives token ttl, the cookie will outlive the token it carries",
			slog.Duration("cookie_ttl", conf.Cookie.TTL),
			slog.Duration("token_ttl", conf.Token.TTL),
		)
	}

	auth := authAdapter{deps.Users}
	authHandler, err := authhandler.NewAuthHandler(&conf, auth, response.NewValidator())
	if err != nil {
		return nil, err
	}
	securityHandler, err := securityhandler.NewSecurityHandler(&conf, securityAdapter{deps.Securities}, response.NewValidator())
	if err != nil {
		return nil, err
	}
	ordersHandler, err := ordershandler.NewOrdersHandler(&conf, ordersAdapter{deps.Orders}, response.NewValidator(), nil)
	if err != nil {
		return nil, err
	}
	ordersHandler.UseInProcessUpdates(func(securityID string) *memory.Subscription {
		return deps.Live.Subscribe(ordersapi.MarketDepthTopic(securityID), streamBuffer)
	})
	calculatorHandler, err := calculatorhandler.NewCalculatorHandler(&conf, calculatorAdapter{deps.Calculator})
	if err != nil {
		return nil, err
	}
	notificationHandler, err := notificationhandler.New(&conf, notificationAdapter{deps.Notifications}, nil)
	if err != nil {
		return nil, err
	}
	notificationHandler.UseInProcessSignals(func(userID string) *memory.Subscription {
		return deps.Live.Subscribe(notificationsapi.LiveTopic(userID), streamBuffer)
	})

	tokens, err := jwt.NewService(conf.Token)
	if err != nil {
		return nil, err
	}
	verifier := session.NewVerifier(tokens, auth)
	authHandler.SetTokenVerifier(verifier)
	securityHandler.SetTokenVerifier(verifier)
	ordersHandler.SetTokenVerifier(verifier)
	calculatorHandler.SetTokenVerifier(verifier)
	notificationHandler.SetTokenVerifier(verifier)

	server := httpserver.NewHttpServer(conf)
	for _, mod := range []module.Module{calculatorHandler, authHandler, securityHandler, ordersHandler, notificationHandler} {
		server.MountModule(apiPrefix, mod)
	}
	return &Server{http: server}, nil
}

// Start serves HTTP until ctx is cancelled, then shuts down gracefully.
func (s *Server) Start(ctx context.Context) error {
	failed := make(chan error, 1)
	go func() { failed <- s.http.Start() }()

	select {
	case err := <-failed:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := s.http.Shutdown(shutdownCtx); err != nil {
		slog.Warn("http shutdown deadline reached; connections closed", slog.Any("error", err))
	}
	return nil
}
