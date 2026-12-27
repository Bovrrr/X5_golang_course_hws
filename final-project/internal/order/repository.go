package order

import "context"

// Repository describes the storage operations required by the business layer.
type Repository interface {
	// Create stores a new order and returns it with the assigned ID. If an order
	// with the same non-empty IdempotencyKey exists, that order is returned.
	Create(ctx context.Context, value Order) (Order, error)
	GetByID(ctx context.Context, id int64) (Order, error)
	// List returns all orders sorted by ID.
	List(ctx context.Context) ([]Order, error)
	// Update atomically reads the order, applies change and saves the result,
	// so concurrent updates of one order are serialized. Only the status and the
	// history entries appended by change are persisted. If change returns an
	// error, nothing is saved and that error is returned.
	Update(ctx context.Context, id int64, change func(*Order) error) (Order, error)
}
