// Package catalog contains the domain model of the product catalog.
package catalog

import (
	"context"
	"errors"
	"time"
)

var (
	ErrProductNotFound = errors.New("product not found")
	ErrInvalidProduct  = errors.New("invalid product")
)

type Product struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Price     int64     `json:"price"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateProductInput struct {
	Name  string `json:"name"`
	Price int64  `json:"price"`
}

// Repository describes the storage of products.
type Repository interface {
	Create(ctx context.Context, value Product) (Product, error)
	GetByID(ctx context.Context, id int64) (Product, error)
	// List returns the products with the given IDs, or all products if there are
	// no IDs, sorted by ID. Unknown IDs are skipped.
	List(ctx context.Context, ids []int64) ([]Product, error)
}
