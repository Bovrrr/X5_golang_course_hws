// Package cart contains the domain model of the shopping cart.
package cart

import (
	"context"
	"errors"
)

var (
	ErrInvalidItem = errors.New("invalid cart item")
	ErrEmptyCart   = errors.New("cart is empty")
)

// Item is what the cart stores.
type Item struct {
	ProductID int64 `json:"product_id"`
	Quantity  int64 `json:"quantity"`
}

// Line is an item together with the current name and price from the catalog.
type Line struct {
	ProductID int64  `json:"product_id"`
	Name      string `json:"name"`
	Price     int64  `json:"price"`
	Quantity  int64  `json:"quantity"`
}

type Cart struct {
	Items      []Line `json:"items"`
	TotalPrice int64  `json:"total_price"`
}

// Repository describes the storage of carts.
type Repository interface {
	// Items returns the items sorted by product ID.
	Items(ctx context.Context, userID string) ([]Item, error)
	// SetItem adds the item or replaces its quantity.
	SetItem(ctx context.Context, userID string, item Item) error
	RemoveItem(ctx context.Context, userID string, productID int64) error
	// Checkout locks the cart, passes its items to place and empties the cart if
	// place succeeds. key identifies this content of the cart: it stays the same
	// when a failed checkout is retried and changes when the cart changes.
	Checkout(ctx context.Context, userID string, place func(key string, items []Item) error) error
}
