package rpc

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	"example.com/order-service/internal/requestid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	requestIDKey    = "x-request-id"
	callTimeout     = 5 * time.Second
	shutdownTimeout = 10 * time.Second
)

// Dial creates a client connection. It connects lazily on the first call.
// Traffic stays inside the Compose network and is not encrypted.
func Dial(address string, options ...grpc.DialOption) (*grpc.ClientConn, error) {
	options = append([]grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(clientInterceptor),
	}, options...)
	conn, err := grpc.NewClient(address, options...)
	if err != nil {
		return nil, fmt.Errorf("client of %s: %w", address, err)
	}
	return conn, nil
}

// clientInterceptor limits the call time, sends the request ID and restores
// domain errors.
func clientInterceptor(ctx context.Context, method string, request, reply any,
	conn *grpc.ClientConn, invoke grpc.UnaryInvoker, options ...grpc.CallOption,
) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, requestIDKey, requestid.From(ctx))
	if err := invoke(ctx, method, request, reply, conn, options...); err != nil {
		return fromStatus(err)
	}
	return nil
}

// NewServer creates a server with logging, panic recovery, error conversion and
// the standard health service.
func NewServer(logger *slog.Logger) *grpc.Server {
	server := grpc.NewServer(grpc.UnaryInterceptor(serverInterceptor(logger)))
	healthpb.RegisterHealthServer(server, health.NewServer())
	return server
}

func serverInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handle grpc.UnaryHandler) (reply any, err error) {
		start := time.Now()
		if values := metadata.ValueFromIncomingContext(ctx, requestIDKey); len(values) > 0 {
			ctx = requestid.NewContext(ctx, values[0])
		}
		log := logger.With(slog.String("method", info.FullMethod), slog.String("request_id", requestid.From(ctx)))
		defer func() {
			if rec := recover(); rec != nil {
				err = fmt.Errorf("panic: %v", rec)
			}
			cause := err
			if err != nil {
				reply, err = nil, toStatus(err)
			}
			attributes := []any{slog.String("code", status.Code(err).String()), slog.String("duration", time.Since(start).String())}
			if cause != nil {
				attributes = append(attributes, slog.String("error", cause.Error()))
			}
			log.Info("grpc request", attributes...)
		}()
		return handle(ctx, request)
	}
}

// Serve runs the server until the context is cancelled and then lets the running
// calls finish.
func Serve(ctx context.Context, server *grpc.Server, address string, logger *slog.Logger) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	serveError := make(chan error, 1)
	go func() {
		logger.Info("starting gRPC server", slog.String("address", address))
		serveError <- server.Serve(listener)
	}()

	select {
	case err := <-serveError:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	force := time.AfterFunc(shutdownTimeout, server.Stop)
	defer force.Stop()
	server.GracefulStop()
	logger.Info("server stopped")
	return nil
}
