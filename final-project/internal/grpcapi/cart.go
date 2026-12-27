package grpcapi

import (
	"context"

	"example.com/order-service/internal/cart"
	cartv1 "example.com/order-service/internal/gen/cart/v1"
	orderv1 "example.com/order-service/internal/gen/order/v1"
	"example.com/order-service/internal/order"
	"google.golang.org/grpc"
)

// Carts is implemented by the cart service and by its client.
type Carts interface {
	Get(ctx context.Context, userID string) (cart.Cart, error)
	SetItem(ctx context.Context, userID string, item cart.Item) (cart.Cart, error)
	RemoveItem(ctx context.Context, userID string, productID int64) (cart.Cart, error)
	Checkout(ctx context.Context, userID string) (order.Order, error)
}

func cartToProto(value cart.Cart) *cartv1.Cart {
	result := &cartv1.Cart{TotalPrice: value.TotalPrice, Items: make([]*cartv1.CartLine, len(value.Items))}
	for i, line := range value.Items {
		result.Items[i] = &cartv1.CartLine{ProductId: line.ProductID, Name: line.Name, Price: line.Price, Quantity: line.Quantity}
	}
	return result
}

func cartFromProto(value *cartv1.Cart) cart.Cart {
	result := cart.Cart{TotalPrice: value.GetTotalPrice(), Items: make([]cart.Line, len(value.GetItems()))}
	for i, line := range value.GetItems() {
		result.Items[i] = cart.Line{ProductID: line.GetProductId(), Name: line.GetName(), Price: line.GetPrice(), Quantity: line.GetQuantity()}
	}
	return result
}

type cartServer struct {
	cartv1.UnimplementedCartServiceServer
	carts Carts
}

func RegisterCarts(server grpc.ServiceRegistrar, carts Carts) {
	cartv1.RegisterCartServiceServer(server, &cartServer{carts: carts})
}

func (s *cartServer) GetCart(ctx context.Context, request *cartv1.GetCartRequest) (*cartv1.Cart, error) {
	found, err := s.carts.Get(ctx, request.GetUserId())
	if err != nil {
		return nil, err
	}
	return cartToProto(found), nil
}

func (s *cartServer) SetCartItem(ctx context.Context, request *cartv1.SetCartItemRequest) (*cartv1.Cart, error) {
	item := cart.Item{ProductID: request.GetProductId(), Quantity: request.GetQuantity()}
	updated, err := s.carts.SetItem(ctx, request.GetUserId(), item)
	if err != nil {
		return nil, err
	}
	return cartToProto(updated), nil
}

func (s *cartServer) RemoveCartItem(ctx context.Context, request *cartv1.RemoveCartItemRequest) (*cartv1.Cart, error) {
	updated, err := s.carts.RemoveItem(ctx, request.GetUserId(), request.GetProductId())
	if err != nil {
		return nil, err
	}
	return cartToProto(updated), nil
}

func (s *cartServer) Checkout(ctx context.Context, request *cartv1.CheckoutRequest) (*orderv1.Order, error) {
	created, err := s.carts.Checkout(ctx, request.GetUserId())
	if err != nil {
		return nil, err
	}
	return orderToProto(created), nil
}

// CartClient calls the cart service over gRPC.
type CartClient struct {
	client cartv1.CartServiceClient
}

func NewCartClient(conn grpc.ClientConnInterface) *CartClient {
	return &CartClient{client: cartv1.NewCartServiceClient(conn)}
}

func (c *CartClient) Get(ctx context.Context, userID string) (cart.Cart, error) {
	reply, err := c.client.GetCart(ctx, &cartv1.GetCartRequest{UserId: userID})
	if err != nil {
		return cart.Cart{}, err
	}
	return cartFromProto(reply), nil
}

func (c *CartClient) SetItem(ctx context.Context, userID string, item cart.Item) (cart.Cart, error) {
	reply, err := c.client.SetCartItem(ctx, &cartv1.SetCartItemRequest{UserId: userID, ProductId: item.ProductID, Quantity: item.Quantity})
	if err != nil {
		return cart.Cart{}, err
	}
	return cartFromProto(reply), nil
}

func (c *CartClient) RemoveItem(ctx context.Context, userID string, productID int64) (cart.Cart, error) {
	reply, err := c.client.RemoveCartItem(ctx, &cartv1.RemoveCartItemRequest{UserId: userID, ProductId: productID})
	if err != nil {
		return cart.Cart{}, err
	}
	return cartFromProto(reply), nil
}

func (c *CartClient) Checkout(ctx context.Context, userID string) (order.Order, error) {
	reply, err := c.client.Checkout(ctx, &cartv1.CheckoutRequest{UserId: userID})
	if err != nil {
		return order.Order{}, err
	}
	return orderFromProto(reply), nil
}
