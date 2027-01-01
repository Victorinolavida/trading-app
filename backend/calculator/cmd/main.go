package main

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"

	"github.com/victorinolavida/calculator/config"
	grpcAdapter "github.com/victorinolavida/calculator/internal/adapters/in/grpc"
	"github.com/victorinolavida/calculator/internal/adapters/out/grpc/securities"
	calculateprice "github.com/victorinolavida/calculator/internal/application/usecases/calculate_price"
	calculateyield "github.com/victorinolavida/calculator/internal/application/usecases/calculate_yield"
	getcashflows "github.com/victorinolavida/calculator/internal/application/usecases/get_cashflows"
	conf "github.com/victorinolavida/pkg/config"
	grpcclient "github.com/victorinolavida/pkg/grpc_client"
	grpcserver "github.com/victorinolavida/pkg/grpc_server"
	"github.com/victorinolavida/pkg/logger"
	calculatorpb "github.com/victorinolavida/proto/calculator"
	"google.golang.org/grpc/reflection"
)

func main() {
	logs := logger.NewLogger()

	cfg, err := conf.NewConfig[config.Config]()
	if err != nil {
		logger.Fatal("error loading configs", slog.Any("error", err))
	}

	securitiesConn, err := grpcclient.NewGRPCClient(cfg.SecuritiesService)
	if err != nil {
		logger.Fatal("error creating securities client", slog.Any("error", err))
	}
	defer securitiesConn.Close()
	securitiesService := securities.New(securitiesConn.Client)

	grpcServer := grpcserver.NewGRPCServer(cfg.GRPC)
	handler := grpcAdapter.NewCalculatorGRPCHandler(
		calculateprice.New(securitiesService, securitiesService),
		calculateyield.New(securitiesService),
		getcashflows.New(securitiesService),
	)
	calculatorpb.RegisterCalculatorServiceServer(grpcServer.Server(), handler)
	reflection.Register(grpcServer.Server())

	listener := grpcServer.Listen()

	go func() {
		if err := grpcServer.Server().Serve(listener); err != nil {
			logger.Fatal("grpc server error", slog.Any("error", err))
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	<-ctx.Done()

	grpcServer.Server().GracefulStop()
	logs.Info("calculator server shutdown successfully")
}
