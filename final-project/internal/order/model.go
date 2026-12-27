// Package order contains the domain model of the order service.
package order

import (
	"slices"
	"time"
)

type Status string

const (
	StatusNew        Status = "new"
	StatusProcessing Status = "processing"
	StatusCompleted  Status = "completed"
	StatusCancelled  Status = "cancelled"
)

// transitions is the single source of truth about statuses: every known status
// is a key, and final statuses have no allowed successors.
var transitions = map[Status][]Status{
	StatusNew:        {StatusProcessing, StatusCancelled},
	StatusProcessing: {StatusCompleted, StatusCancelled},
	StatusCompleted:  nil,
	StatusCancelled:  nil,
}

// IsKnown reports whether s is one of the order statuses.
func (s Status) IsKnown() bool {
	_, ok := transitions[s]
	return ok
}

// CanTransitionTo reports whether an order may move from s to next.
func (s Status) CanTransitionTo(next Status) bool {
	return slices.Contains(transitions[s], next)
}

type Item struct {
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Price    int64  `json:"price"`
}

type StatusChange struct {
	Status    Status    `json:"status"`
	ChangedAt time.Time `json:"changed_at"`
}

type Order struct {
	ID         int64          `json:"id"`
	Items      []Item         `json:"items"`
	TotalPrice int64          `json:"total_price"`
	Status     Status         `json:"status"`
	CreatedAt  time.Time      `json:"created_at"`
	History    []StatusChange `json:"-"`
	// IdempotencyKey, when set, makes a repeated creation return the first order.
	IdempotencyKey string `json:"-"`
}

type CreateOrderInput struct {
	Items []Item `json:"items"`
	// IdempotencyKey is set by the cart service, never by HTTP clients.
	IdempotencyKey string `json:"-"`
}

type UpdateStatusInput struct {
	Status Status `json:"status"`
}
