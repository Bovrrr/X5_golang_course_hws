package service

import (
	"context"
	"slices"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
	now        func() time.Time
}

func NewOrderService(repository order.Repository, now func() time.Time) *OrderService {
	return &OrderService{repository: repository, now: now}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	total, err := calculateTotal(input.Items)
	if err != nil {
		return order.Order{}, err
	}

	createdAt := s.now()
	return s.repository.Create(ctx, order.Order{
		Items:      input.Items,
		TotalPrice: total,
		Status:     order.StatusNew,
		CreatedAt:  createdAt,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: createdAt}},
	})
}

// calculateTotal validates order items and returns the sum of price * quantity.
func calculateTotal(items []order.Item) (int64, error) {
	if len(items) == 0 {
		return 0, order.ErrInvalidOrder
	}
	total := int64(0)
	for _, o := range items {
		if o.Name == "" || o.Quantity <= 0 || o.Price <= 0 {
			return 0, order.ErrInvalidOrder
		}
		total += int64(o.Quantity) * o.Price
	}
	return total, nil
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	if !isKnownStatus(status) {
		return order.Order{}, order.ErrInvalidStatus
	}

	current, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	if !canTransition(current.Status, status) {
		return order.Order{}, order.ErrInvalidStatusTransition
	}

	current.Status = status
	current.History = append(current.History, order.StatusChange{Status: status, ChangedAt: s.now()})
	return s.repository.Update(ctx, current)
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	current, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return current.History, nil
}

func isKnownStatus(status order.Status) bool {
	switch status {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
		return true
	default:
		return false
	}
}

// canTransition reports whether an order may move from one status to another.
func canTransition(from, to order.Status) bool {
	allowed := map[order.Status][]order.Status{
		order.StatusNew:        {order.StatusProcessing, order.StatusCancelled},
		order.StatusProcessing: {order.StatusCompleted, order.StatusCancelled},
	}
	return slices.Contains(allowed[from], to)
}
