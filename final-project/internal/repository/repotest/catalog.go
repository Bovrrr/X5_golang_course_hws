package repotest

import (
	"context"
	"testing"
	"time"

	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Catalog checks an implementation; newRepository must return an empty repository.
func Catalog(t *testing.T, newRepository func(t *testing.T) catalog.Repository) {
	ctx := context.Background()
	svc := service.NewCatalogService(newRepository(t), time.Now)

	keyboard, err := svc.Create(ctx, catalog.CreateProductInput{Name: "Keyboard", Price: 500000})
	require.NoError(t, err)
	mouse, err := svc.Create(ctx, catalog.CreateProductInput{Name: "Mouse", Price: 100000})
	require.NoError(t, err)

	found, err := svc.GetByID(ctx, mouse.ID)
	require.NoError(t, err)
	assert.Equal(t, mouse, found)

	all, err := svc.List(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, []catalog.Product{keyboard, mouse}, all)

	some, err := svc.List(ctx, []int64{mouse.ID, 999})
	require.NoError(t, err)
	assert.Equal(t, []catalog.Product{mouse}, some)

	_, err = svc.GetByID(ctx, 999)
	require.ErrorIs(t, err, catalog.ErrProductNotFound)
}
