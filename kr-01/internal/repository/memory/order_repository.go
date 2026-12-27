package memory

import (
	"context"
	"slices"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	items  []order.Order
	nextID int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		items:  make([]order.Order, 0),
		nextID: 1,
	}
}

func (r *OrderRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	stored := cloneOrder(value)
	stored.ID = r.nextID
	r.nextID++
	r.items = append(r.items, stored)
	return cloneOrder(stored), nil
}

func (r *OrderRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	for _, o := range r.items {
		if o.ID == id {
			return cloneOrder(o), nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

func (r *OrderRepository) List(_ context.Context) ([]order.Order, error) {
	result := make([]order.Order, 0, len(r.items))
	for _, o := range r.items {
		result = append(result, cloneOrder(o))
	}
	return result, nil
}

func (r *OrderRepository) Update(_ context.Context, value order.Order) (order.Order, error) {
	for i := range r.items {
		if r.items[i].ID == value.ID {
			r.items[i] = cloneOrder(value)
			return cloneOrder(r.items[i]), nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

// cloneOrder returns a copy that shares no slices with the original,
// so callers cannot change stored orders behind the repository's back.
func cloneOrder(value order.Order) order.Order {
	value.Items = slices.Clone(value.Items)
	value.History = slices.Clone(value.History)
	return value
}
