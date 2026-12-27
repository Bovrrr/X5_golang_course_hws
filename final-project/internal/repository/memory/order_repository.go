// Package memory is an in-process order repository. The API tests use it to run
// without a database.
package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	mu    sync.RWMutex
	items []order.Order // the order with ID n is stored at index n-1
	byKey map[string]int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{byKey: make(map[string]int64)}
}

func (r *OrderRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if id, ok := r.byKey[value.IdempotencyKey]; ok {
		return cloneOrder(r.items[id-1]), nil
	}
	stored := cloneOrder(value)
	stored.IdempotencyKey = ""
	stored.ID = int64(len(r.items)) + 1
	r.items = append(r.items, stored)
	if value.IdempotencyKey != "" {
		r.byKey[value.IdempotencyKey] = stored.ID
	}
	return cloneOrder(stored), nil
}

func (r *OrderRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if !r.exists(id) {
		return order.Order{}, order.ErrOrderNotFound
	}
	return cloneOrder(r.items[id-1]), nil
}

func (r *OrderRepository) List(_ context.Context) ([]order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]order.Order, 0, len(r.items))
	for _, o := range r.items {
		result = append(result, cloneOrder(o))
	}
	return result, nil
}

func (r *OrderRepository) Update(_ context.Context, id int64, change func(*order.Order) error) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.exists(id) {
		return order.Order{}, order.ErrOrderNotFound
	}
	updated := cloneOrder(r.items[id-1])
	if err := change(&updated); err != nil {
		return order.Order{}, err
	}
	r.items[id-1].Status = updated.Status
	r.items[id-1].History = slices.Clone(updated.History)
	return cloneOrder(r.items[id-1]), nil
}

func (r *OrderRepository) exists(id int64) bool {
	return id >= 1 && id <= int64(len(r.items))
}

// cloneOrder returns a copy that shares no slices with the original,
// so callers cannot change stored orders behind the repository's back.
func cloneOrder(value order.Order) order.Order {
	value.Items = slices.Clone(value.Items)
	value.History = slices.Clone(value.History)
	return value
}
