// Command app runs the whole backend as a modular monolith. The HTTP gateway,
// users, securities, calculator, orders and notifications live in one process
// and call each other through their public api packages.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/victorinolavida/app/config"
	usersapi "github.com/victorinolavida/auth/api"
	calculatorapi "github.com/victorinolavida/calculator/api"
	gatewayapi "github.com/victorinolavida/gateway/api"
	ordersapi "github.com/victorinolavida/orders/api"
	"github.com/victorinolavida/pkg/broker/memory"
	pkgconfig "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/database"
	"github.com/victorinolavida/pkg/logger"
	securitiesapi "github.com/victorinolavida/securities/api"
	notificationsapi "module/api"
)

func main() {
	conf, err := pkgconfig.NewConfig[config.Config]()
	if err != nil {
		logger.Fatal("error loading config", slog.Any("error", err))
	}
	logger.NewLogger("app", conf.Env)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, *conf); err != nil {
		logger.Fatal("app stopped with an error", slog.Any("error", err))
	}
	slog.Info("app shutdown successfully")
}

// run blocks until ctx is cancelled or a module fails. The pools close after
// every module has stopped.
func run(ctx context.Context, conf config.Config) error {
	if err := conf.Validate(); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	pools := make(map[string]*pgxpool.Pool)
	for _, schema := range []string{usersapi.Schema, securitiesapi.Schema, ordersapi.Schema, notificationsapi.Schema} {
		pool, err := database.NewPool(ctx, conf.DatabaseFor(schema))
		if err != nil {
			return fmt.Errorf("connect to the %s schema: %w", schema, err)
		}
		defer pool.Close()
		pools[schema] = pool
	}
	// Live updates only reach the clients connected to this process.
	live := memory.NewBus()

	users, err := usersapi.New(usersapi.Deps{
		Pool:          pools[usersapi.Schema],
		Env:           conf.Env,
		Token:         conf.Token,
		PasswordReset: conf.PasswordReset,
	})
	if err != nil {
		return fmt.Errorf("users module: %w", err)
	}
	securities := securitiesapi.New(pools[securitiesapi.Schema])
	calculator, err := calculatorapi.New(calculatorapi.Deps{
		Security: calculatorSecurities{securities},
		Udi:      calculatorSecurities{securities},
	})
	if err != nil {
		return fmt.Errorf("calculator module: %w", err)
	}
	notifications := notificationsapi.New(notificationsapi.Deps{Pool: pools[notificationsapi.Schema], Live: live})
	orders, err := ordersapi.New(ctx, ordersapi.Deps{
		Pool:                  pools[ordersapi.Schema],
		Live:                  live,
		AllowInternalCrossing: conf.AllowInternalCrossing,
		Users:                 orderUsers{users},
		Securities:            orderSecurities{securities},
		Calculator:            orderCalculator{calculator},
		Notifications:         notifications,
	})
	if err != nil {
		return fmt.Errorf("orders module: %w", err)
	}
	server, err := gatewayapi.New(conf.Gateway(), gatewayapi.Deps{
		Users:         users,
		Securities:    securities,
		Orders:        orders,
		Calculator:    calculator,
		Notifications: notifications,
		Live:          live,
	})
	if err != nil {
		return fmt.Errorf("gateway: %w", err)
	}

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return named("orders module", orders.Start(ctx)) })
	g.Go(func() error { return named("gateway", server.Start(ctx)) })
	if err := g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

func named(component string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", component, err)
	}
	return nil
}
