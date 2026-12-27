package rpc

import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// Ready returns a check of the health service behind every connection.
func Ready(conns ...*grpc.ClientConn) func(context.Context) error {
	return func(ctx context.Context) error {
		for _, conn := range conns {
			reply, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
			if err != nil {
				return err
			}
			if reply.GetStatus() != healthpb.HealthCheckResponse_SERVING {
				return fmt.Errorf("%w: %s is %s", ErrUnavailable, conn.Target(), reply.GetStatus())
			}
		}
		return nil
	}
}
