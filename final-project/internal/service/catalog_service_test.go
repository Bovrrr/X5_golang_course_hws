package service_test

import (
	"context"
	"testing"
	"time"

	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCatalogCreate(t *testing.T) {
	tests := []struct {
		name    string
		input   catalog.CreateProductInput
		wantErr error
	}{
		{name: "valid", input: catalog.CreateProductInput{Name: "  Keyboard ", Price: 1}},
		{name: "blank name", input: catalog.CreateProductInput{Name: "   ", Price: 1}, wantErr: catalog.ErrInvalidProduct},
		{name: "zero byte", input: catalog.CreateProductInput{Name: "a\x00", Price: 1}, wantErr: catalog.ErrInvalidProduct},
		{name: "free product", input: catalog.CreateProductInput{Name: "Air", Price: 0}, wantErr: catalog.ErrInvalidProduct},
		{name: "negative price", input: catalog.CreateProductInput{Name: "Air", Price: -1}, wantErr: catalog.ErrInvalidProduct},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := service.NewCatalogService(memory.NewCatalogRepository(), time.Now)

			got, err := svc.Create(context.Background(), tt.input)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "Keyboard", got.Name)
		})
	}
}
