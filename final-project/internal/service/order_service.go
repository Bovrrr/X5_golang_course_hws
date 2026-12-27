// Package service implements the business rules of the order service.
package service

import (
	"context"
	"math"
	"strings"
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

	createdAt := s.timestamp()
	return s.repository.Create(ctx, order.Order{
		IdempotencyKey: input.IdempotencyKey,

		Items:      input.Items,
		TotalPrice: total,
		Status:     order.StatusNew,
		CreatedAt:  createdAt,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: createdAt}},
	})
}

// timestamp returns the current time with the precision PostgreSQL keeps, so the
// response to a write equals what a later read returns.
func (s *OrderService) timestamp() time.Time {
	return s.now().UTC().Truncate(time.Microsecond)
}

// calculateTotal validates order items and returns the sum of price * quantity.
func calculateTotal(items []order.Item) (int64, error) {
	if len(items) == 0 {
		return 0, order.ErrInvalidOrder
	}
	total := int64(0)
	for _, item := range items {
		if !validItem(item) {
			return 0, order.ErrInvalidOrder
		}
		quantity := int64(item.Quantity)
		if item.Price > (math.MaxInt64-total)/quantity {
			return 0, order.ErrInvalidOrder // the total would overflow int64
		}
		total += quantity * item.Price
	}
	return total, nil
}

func validItem(item order.Item) bool {
	return item.Name != "" && !strings.ContainsRune(item.Name, 0) &&
		item.Quantity > 0 && item.Quantity <= math.MaxInt32 &&
		item.Price > 0
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	if !status.IsKnown() {
		return order.Order{}, order.ErrInvalidStatus
	}

	// The rule runs inside Update, while the repository holds the order locked.
	return s.repository.Update(ctx, id, func(current *order.Order) error {
		if !current.Status.CanTransitionTo(status) {
			return order.ErrInvalidStatusTransition
		}
		current.Status = status
		current.History = append(current.History, order.StatusChange{Status: status, ChangedAt: s.timestamp()})
		return nil
	})
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	current, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return current.History, nil
}
