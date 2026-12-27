package service

import (
	"context"
	"strings"
	"time"

	"example.com/order-service/internal/catalog"
)

type CatalogService struct {
	repository catalog.Repository
	now        func() time.Time
}

func NewCatalogService(repository catalog.Repository, now func() time.Time) *CatalogService {
	return &CatalogService{repository: repository, now: now}
}

func (s *CatalogService) Create(ctx context.Context, input catalog.CreateProductInput) (catalog.Product, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || strings.ContainsRune(name, 0) || input.Price <= 0 {
		return catalog.Product{}, catalog.ErrInvalidProduct
	}
	return s.repository.Create(ctx, catalog.Product{
		Name:      name,
		Price:     input.Price,
		CreatedAt: s.now().UTC().Truncate(time.Microsecond),
	})
}

func (s *CatalogService) GetByID(ctx context.Context, id int64) (catalog.Product, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *CatalogService) List(ctx context.Context, ids []int64) ([]catalog.Product, error) {
	return s.repository.List(ctx, ids)
}
