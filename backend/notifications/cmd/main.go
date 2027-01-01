package main

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"

	"github.com/victorinolavida/notifications/config"
	grpcAdapter "github.com/victorinolavida/notifications/internal/adapters/in/grpc"
	consumer "github.com/victorinolavida/notifications/internal/adapters/in/rabbitmq"
	"github.com/victorinolavida/notifications/internal/adapters/out/postgres"
	live "github.com/victorinolavida/notifications/internal/adapters/out/rabbitmq"
	countunread "github.com/victorinolavida/notifications/internal/application/usecases/count_unread"
	listnotifications "github.com/victorinolavida/notifications/internal/application/usecases/list_notifications"
	markallread "github.com/victorinolavida/notifications/internal/application/usecases/mark_all_read"
	markread "github.com/victorinolavida/notifications/internal/application/usecases/mark_read"
	recordnotification "github.com/victorinolavida/notifications/internal/application/usecases/record_notification"
	"github.com/victorinolavida/pkg/broker/rabbitmq"
	conf "github.com/victorinolavida/pkg/config"
	"github.com/victorinolavida/pkg/database"
	grpcserver "github.com/victorinolavida/pkg/grpc_server"
	"github.com/victorinolavida/pkg/logger"
	notificationpb "github.com/victorinolavida/proto/notification"
	"google.golang.org/grpc/reflection"
)

func main() {
	logs := logger.NewLogger()

	cfg, err := conf.NewConfig[config.Config]()
	if err != nil {
		logger.Fatal("error loading configs", slog.Any("error", err))
	}
	if cfg.Consumer.Exchange == "" || cfg.Consumer.Queue == "" {
		logger.Fatal("consumer exchange and queue are required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	pool, err := database.NewPool(ctx, cfg.Database)
	if err != nil {
		logger.Fatal("error connecting to db", slog.Any("error", err))
	}
	defer pool.Close()

	broker, err := rabbitmq.NewClientFromConfig(cfg.RabbitMQ)
	if err != nil {
		logger.Fatal("error connecting to rabbitmq", slog.Any("error", err))
	}
	defer broker.Close()

	repo := postgres.NewNotificationRepository(pool)
	liveNotifier := live.NewLiveNotifier(broker)
	defer liveNotifier.Close()

	record := recordnotification.New(repo, liveNotifier)
	orderEvents := consumer.NewNotificationConsumer(broker, cfg.Consumer.Exchange, cfg.Consumer.Queue, record)
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		orderEvents.Run(ctx)
	}()

	grpcServer := grpcserver.NewGRPCServer(cfg.GRPC)
	handler := grpcAdapter.NewNotificationGRPCHandler(
		listnotifications.New(repo),
		countunread.New(repo),
		markread.New(repo),
		markallread.New(repo),
	)
	notificationpb.RegisterNotificationServiceServer(grpcServer.Server(), handler)
	reflection.Register(grpcServer.Server())

	listener := grpcServer.Listen()
	go func() {
		if err := grpcServer.Server().Serve(listener); err != nil {
			logs.Error("grpc server error", slog.Any("error", err))
			stop()
		}
	}()

	<-ctx.Done()

	grpcServer.Server().GracefulStop()
	<-consumerDone
	logs.Info("notifications server shutdown successfully")
}
