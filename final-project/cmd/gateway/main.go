// Command gateway is the public HTTP API in front of the gRPC services.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/app"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/config"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/rpc"
	"google.golang.org/grpc"
)

const shutdownTimeout = 10 * time.Second

// @title						Order Service API
// @version					2.0
// @description				Catalog, cart and orders. The gateway translates HTTP into gRPC calls.
// @BasePath					/
// @securityDefinitions.apikey	BearerAuth
// @in							header
// @name						Authorization
// @description				Type "Bearer" followed by a space and the token from /api/v1/auth/token.
func main() {
	app.Main("gateway", run)
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadGateway(os.Getenv)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	var conns []*grpc.ClientConn
	for _, address := range []string{cfg.OrdersAddr, cfg.CatalogAddr, cfg.CartAddr} {
		conn, err := rpc.Dial(address)
		if err != nil {
			return err
		}
		defer conn.Close()
		conns = append(conns, conn)
	}
	services := handler.Services{
		Orders:  grpcapi.NewOrderClient(conns[0]),
		Catalog: grpcapi.NewCatalogClient(conns[1]),
		Carts:   grpcapi.NewCartClient(conns[2]),
		Ready:   rpc.Ready(conns...),
	}
	authenticator := auth.New(cfg.Login, cfg.Password, cfg.JWTSecret, cfg.TokenTTL, time.Now)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler.NewRouter(services, authenticator, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       time.Minute,
	}

	serveError := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", slog.String("address", cfg.HTTPAddr))
		serveError <- server.ListenAndServe()
	}()

	select {
	case err := <-serveError:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	// Stop accepting connections and let the running requests finish.
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveError; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	logger.Info("server stopped")
	return nil
}
