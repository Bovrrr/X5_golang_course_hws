// Package rpc holds what every gRPC server and client of the project shares.
package rpc

import (
	"context"
	"errors"
	"fmt"

	"example.com/order-service/internal/cart"
	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/order"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ErrUnavailable means that a service did not answer.
var ErrUnavailable = errors.New("service unavailable")

const errorDomain = "order-service"

// domainErrors describes how every domain error crosses the network. The reason
// tells apart errors that share a gRPC code.
var domainErrors = []struct {
	err    error
	code   codes.Code
	reason string
}{
	{order.ErrOrderNotFound, codes.NotFound, "ORDER_NOT_FOUND"},
	{order.ErrInvalidOrder, codes.InvalidArgument, "INVALID_ORDER"},
	{order.ErrInvalidStatus, codes.InvalidArgument, "INVALID_STATUS"},
	{order.ErrInvalidStatusTransition, codes.FailedPrecondition, "INVALID_STATUS_TRANSITION"},
	{catalog.ErrProductNotFound, codes.NotFound, "PRODUCT_NOT_FOUND"},
	{catalog.ErrInvalidProduct, codes.InvalidArgument, "INVALID_PRODUCT"},
	{cart.ErrInvalidItem, codes.InvalidArgument, "INVALID_CART_ITEM"},
	{cart.ErrEmptyCart, codes.FailedPrecondition, "EMPTY_CART"},
}

// toStatus converts an error of a handler into what is sent to the client.
// Unknown errors are not exposed.
func toStatus(err error) error {
	for _, known := range domainErrors {
		if !errors.Is(err, known.err) {
			continue
		}
		result := status.New(known.code, known.err.Error())
		detailed, detailsErr := result.WithDetails(&errdetails.ErrorInfo{Reason: known.reason, Domain: errorDomain})
		if detailsErr != nil {
			return result.Err()
		}
		return detailed.Err()
	}
	switch {
	case errors.Is(err, ErrUnavailable):
		return status.Error(codes.Unavailable, "a dependency is unavailable")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	default:
		return status.Error(codes.Internal, "internal error")
	}
}

// fromStatus restores the domain error on the client side, so errors.Is works
// the same way as inside one process.
func fromStatus(err error) error {
	received := status.Convert(err)
	for _, detail := range received.Details() {
		info, ok := detail.(*errdetails.ErrorInfo)
		if !ok || info.Domain != errorDomain {
			continue
		}
		for _, known := range domainErrors {
			if known.reason == info.Reason {
				return known.err
			}
		}
	}
	if code := received.Code(); code == codes.Unavailable || code == codes.DeadlineExceeded {
		return fmt.Errorf("%w: %s", ErrUnavailable, received.Message())
	}
	return err
}
