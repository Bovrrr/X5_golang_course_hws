package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/catalog"
)

type CatalogRepository struct {
	mu    sync.RWMutex
	items []catalog.Product // the product with ID n is stored at index n-1
}

func NewCatalogRepository() *CatalogRepository {
	return &CatalogRepository{}
}

func (r *CatalogRepository) Create(_ context.Context, value catalog.Product) (catalog.Product, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value.ID = int64(len(r.items)) + 1
	r.items = append(r.items, value)
	return value, nil
}

func (r *CatalogRepository) GetByID(_ context.Context, id int64) (catalog.Product, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if id < 1 || id > int64(len(r.items)) {
		return catalog.Product{}, catalog.ErrProductNotFound
	}
	return r.items[id-1], nil
}

func (r *CatalogRepository) List(_ context.Context, ids []int64) ([]catalog.Product, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]catalog.Product, 0, len(r.items))
	for _, p := range r.items {
		if len(ids) == 0 || slices.Contains(ids, p.ID) {
			result = append(result, p)
		}
	}
	return result, nil
}
