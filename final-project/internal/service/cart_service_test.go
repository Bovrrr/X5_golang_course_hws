package service_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"example.com/order-service/internal/cart"
	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingOrders is an order service that is down.
type failingOrders struct{ err error }

func (f failingOrders) Create(context.Context, order.CreateOrderInput) (order.Order, error) {
	return order.Order{}, f.err
}

// newCart returns a cart service over a catalog with one product, ID 1.
func newCart(t *testing.T, orders service.OrderCreator) *service.CartService {
	t.Helper()
	products := service.NewCatalogService(memory.NewCatalogRepository(), time.Now)
	_, err := products.Create(context.Background(), catalog.CreateProductInput{Name: "Keyboard", Price: 500})
	require.NoError(t, err)
	return service.NewCartService(memory.NewCartRepository(), products, orders)
}

func TestCartSetItem(t *testing.T) {
	tests := []struct {
		name    string
		item    cart.Item
		wantErr error
	}{
		{name: "valid", item: cart.Item{ProductID: 1, Quantity: 3}},
		{name: "zero quantity", item: cart.Item{ProductID: 1, Quantity: 0}, wantErr: cart.ErrInvalidItem},
		{name: "huge quantity", item: cart.Item{ProductID: 1, Quantity: math.MaxInt32 + 1}, wantErr: cart.ErrInvalidItem},
		{name: "unknown product", item: cart.Item{ProductID: 9, Quantity: 1}, wantErr: catalog.ErrProductNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newCart(t, failingOrders{})

			got, err := svc.SetItem(context.Background(), "demo", tt.item)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, int64(1500), got.TotalPrice)
			assert.Equal(t, "Keyboard", got.Items[0].Name)
		})
	}
}

func TestCartCheckout(t *testing.T) {
	ctx := context.Background()
	orders, _ := newService()
	svc := newCart(t, orders)

	_, err := svc.Checkout(ctx, "demo")
	require.ErrorIs(t, err, cart.ErrEmptyCart)

	_, err = svc.SetItem(ctx, "demo", cart.Item{ProductID: 1, Quantity: 2})
	require.NoError(t, err)
	created, err := svc.Checkout(ctx, "demo")
	require.NoError(t, err)
	assert.Equal(t, int64(1000), created.TotalPrice)
	assert.Equal(t, []order.Item{{Name: "Keyboard", Quantity: 2, Price: 500}}, created.Items)

	after, err := svc.Get(ctx, "demo")
	require.NoError(t, err)
	assert.Empty(t, after.Items)
}

func TestCartSurvivesFailedCheckout(t *testing.T) {
	ctx := context.Background()
	down := errors.New("orders are down")
	svc := newCart(t, failingOrders{err: down})
	_, err := svc.SetItem(ctx, "demo", cart.Item{ProductID: 1, Quantity: 1})
	require.NoError(t, err)

	_, err = svc.Checkout(ctx, "demo")
	require.ErrorIs(t, err, down)

	got, err := svc.Get(ctx, "demo")
	require.NoError(t, err)
	assert.Len(t, got.Items, 1)
}
