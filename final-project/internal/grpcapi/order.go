// Package grpcapi adapts the domain to the gRPC contracts: servers call the
// services, clients look like the services to their callers.
package grpcapi

import (
	"context"

	orderv1 "example.com/order-service/internal/gen/order/v1"
	"example.com/order-service/internal/order"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// statuses maps domain statuses to the contract. An unknown status becomes
// UNSPECIFIED and back an empty string, which the service rejects.
var statuses = map[order.Status]orderv1.Status{
	order.StatusNew:        orderv1.Status_STATUS_NEW,
	order.StatusProcessing: orderv1.Status_STATUS_PROCESSING,
	order.StatusCompleted:  orderv1.Status_STATUS_COMPLETED,
	order.StatusCancelled:  orderv1.Status_STATUS_CANCELLED,
}

func statusFromProto(value orderv1.Status) order.Status {
	for domain, proto := range statuses {
		if proto == value {
			return domain
		}
	}
	return ""
}

func itemsToProto(items []order.Item) []*orderv1.Item {
	result := make([]*orderv1.Item, len(items))
	for i, item := range items {
		result[i] = &orderv1.Item{Name: item.Name, Quantity: int64(item.Quantity), Price: item.Price}
	}
	return result
}

func itemsFromProto(items []*orderv1.Item) []order.Item {
	result := make([]order.Item, len(items))
	for i, item := range items {
		result[i] = order.Item{Name: item.GetName(), Quantity: int(item.GetQuantity()), Price: item.GetPrice()}
	}
	return result
}

func orderToProto(value order.Order) *orderv1.Order {
	return &orderv1.Order{
		Id:         value.ID,
		Items:      itemsToProto(value.Items),
		TotalPrice: value.TotalPrice,
		Status:     statuses[value.Status],
		CreatedAt:  timestamppb.New(value.CreatedAt),
	}
}

func orderFromProto(value *orderv1.Order) order.Order {
	return order.Order{
		ID:         value.GetId(),
		Items:      itemsFromProto(value.GetItems()),
		TotalPrice: value.GetTotalPrice(),
		Status:     statusFromProto(value.GetStatus()),
		CreatedAt:  value.GetCreatedAt().AsTime(),
	}
}

// Orders is implemented by the order service and by its client.
type Orders interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type orderServer struct {
	orderv1.UnimplementedOrderServiceServer
	orders Orders
}

func RegisterOrders(server grpc.ServiceRegistrar, orders Orders) {
	orderv1.RegisterOrderServiceServer(server, &orderServer{orders: orders})
}

func (s *orderServer) CreateOrder(ctx context.Context, request *orderv1.CreateOrderRequest) (*orderv1.Order, error) {
	created, err := s.orders.Create(ctx, order.CreateOrderInput{
		Items:          itemsFromProto(request.GetItems()),
		IdempotencyKey: request.GetIdempotencyKey(),
	})
	if err != nil {
		return nil, err
	}
	return orderToProto(created), nil
}

func (s *orderServer) GetOrder(ctx context.Context, request *orderv1.GetOrderRequest) (*orderv1.Order, error) {
	found, err := s.orders.GetByID(ctx, request.GetId())
	if err != nil {
		return nil, err
	}
	return orderToProto(found), nil
}

func (s *orderServer) ListOrders(ctx context.Context, _ *orderv1.ListOrdersRequest) (*orderv1.ListOrdersResponse, error) {
	orders, err := s.orders.List(ctx)
	if err != nil {
		return nil, err
	}
	response := &orderv1.ListOrdersResponse{Orders: make([]*orderv1.Order, len(orders))}
	for i, value := range orders {
		response.Orders[i] = orderToProto(value)
	}
	return response, nil
}

func (s *orderServer) UpdateOrderStatus(ctx context.Context, request *orderv1.UpdateOrderStatusRequest) (*orderv1.Order, error) {
	updated, err := s.orders.UpdateStatus(ctx, request.GetId(), statusFromProto(request.GetStatus()))
	if err != nil {
		return nil, err
	}
	return orderToProto(updated), nil
}

func (s *orderServer) GetOrderHistory(ctx context.Context, request *orderv1.GetOrderHistoryRequest) (*orderv1.GetOrderHistoryResponse, error) {
	changes, err := s.orders.History(ctx, request.GetId())
	if err != nil {
		return nil, err
	}
	response := &orderv1.GetOrderHistoryResponse{Changes: make([]*orderv1.StatusChange, len(changes))}
	for i, change := range changes {
		response.Changes[i] = &orderv1.StatusChange{Status: statuses[change.Status], ChangedAt: timestamppb.New(change.ChangedAt)}
	}
	return response, nil
}

// OrderClient calls the order service over gRPC.
type OrderClient struct {
	client orderv1.OrderServiceClient
}

func NewOrderClient(conn grpc.ClientConnInterface) *OrderClient {
	return &OrderClient{client: orderv1.NewOrderServiceClient(conn)}
}

func (c *OrderClient) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	reply, err := c.client.CreateOrder(ctx, &orderv1.CreateOrderRequest{
		Items:          itemsToProto(input.Items),
		IdempotencyKey: input.IdempotencyKey,
	})
	if err != nil {
		return order.Order{}, err
	}
	return orderFromProto(reply), nil
}

func (c *OrderClient) GetByID(ctx context.Context, id int64) (order.Order, error) {
	reply, err := c.client.GetOrder(ctx, &orderv1.GetOrderRequest{Id: id})
	if err != nil {
		return order.Order{}, err
	}
	return orderFromProto(reply), nil
}

func (c *OrderClient) List(ctx context.Context) ([]order.Order, error) {
	reply, err := c.client.ListOrders(ctx, &orderv1.ListOrdersRequest{})
	if err != nil {
		return nil, err
	}
	orders := make([]order.Order, len(reply.GetOrders()))
	for i, value := range reply.GetOrders() {
		orders[i] = orderFromProto(value)
	}
	return orders, nil
}

func (c *OrderClient) UpdateStatus(ctx context.Context, id int64, value order.Status) (order.Order, error) {
	reply, err := c.client.UpdateOrderStatus(ctx, &orderv1.UpdateOrderStatusRequest{Id: id, Status: statuses[value]})
	if err != nil {
		return order.Order{}, err
	}
	return orderFromProto(reply), nil
}

func (c *OrderClient) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	reply, err := c.client.GetOrderHistory(ctx, &orderv1.GetOrderHistoryRequest{Id: id})
	if err != nil {
		return nil, err
	}
	changes := make([]order.StatusChange, len(reply.GetChanges()))
	for i, change := range reply.GetChanges() {
		changes[i] = order.StatusChange{Status: statusFromProto(change.GetStatus()), ChangedAt: change.GetChangedAt().AsTime()}
	}
	return changes, nil
}
