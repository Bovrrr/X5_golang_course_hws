// Command orders runs the order service.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"example.com/order-service/internal/app"
	"example.com/order-service/internal/config"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/rpc"
	"example.com/order-service/internal/service"
	"example.com/order-service/migrations"
)

func main() {
	app.Main("orders", run)
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadService(os.Getenv)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, migrations.Orders())
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	server := rpc.NewServer(logger)
	grpcapi.RegisterOrders(server, service.NewOrderService(postgres.NewOrderRepository(pool), time.Now))
	return rpc.Serve(ctx, server, cfg.GRPCAddr, logger)
}
