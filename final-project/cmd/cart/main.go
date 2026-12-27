// Command cart runs the cart service.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"example.com/order-service/internal/app"
	"example.com/order-service/internal/config"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/rpc"
	"example.com/order-service/internal/service"
	"example.com/order-service/migrations"
)

func main() {
	app.Main("cart", run)
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadCart(os.Getenv)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	pool, err := postgres.Connect(ctx, cfg.DatabaseURL, migrations.Cart())
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	catalogConn, err := rpc.Dial(cfg.CatalogAddr)
	if err != nil {
		return err
	}
	defer catalogConn.Close()
	ordersConn, err := rpc.Dial(cfg.OrdersAddr)
	if err != nil {
		return err
	}
	defer ordersConn.Close()

	carts := service.NewCartService(postgres.NewCartRepository(pool),
		grpcapi.NewCatalogClient(catalogConn), grpcapi.NewOrderClient(ordersConn))
	server := rpc.NewServer(logger)
	grpcapi.RegisterCarts(server, carts)
	return rpc.Serve(ctx, server, cfg.GRPCAddr, logger)
}
