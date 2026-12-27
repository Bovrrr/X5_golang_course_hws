package repotest

import (
	"context"
	"errors"
	"sync"
	"testing"

	"example.com/order-service/internal/cart"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Cart checks an implementation; newRepository must return an empty repository.
func Cart(t *testing.T, newRepository func(t *testing.T) cart.Repository) {
	ctx := context.Background()
	const user = "demo"
	errPlace := errors.New("order service is down")

	// failedCheckout returns what place got and leaves the cart as it was.
	failedCheckout := func(t *testing.T, repo cart.Repository) (string, []cart.Item) {
		var (
			key   string
			items []cart.Item
		)
		err := repo.Checkout(ctx, user, func(k string, i []cart.Item) error {
			key, items = k, i
			return errPlace
		})
		require.ErrorIs(t, err, errPlace)
		return key, items
	}

	t.Run("set replaces the quantity and remove deletes", func(t *testing.T) {
		repo := newRepository(t)
		require.NoError(t, repo.SetItem(ctx, user, cart.Item{ProductID: 2, Quantity: 1}))
		require.NoError(t, repo.SetItem(ctx, user, cart.Item{ProductID: 1, Quantity: 5}))
		require.NoError(t, repo.SetItem(ctx, user, cart.Item{ProductID: 2, Quantity: 3}))

		items, err := repo.Items(ctx, user)
		require.NoError(t, err)
		assert.Equal(t, []cart.Item{{ProductID: 1, Quantity: 5}, {ProductID: 2, Quantity: 3}}, items)

		require.NoError(t, repo.RemoveItem(ctx, user, 1))
		items, err = repo.Items(ctx, user)
		require.NoError(t, err)
		assert.Equal(t, []cart.Item{{ProductID: 2, Quantity: 3}}, items)

		others, err := repo.Items(ctx, "someone else")
		require.NoError(t, err)
		assert.Empty(t, others)
	})

	t.Run("key survives a failed checkout and changes with the cart", func(t *testing.T) {
		repo := newRepository(t)
		require.NoError(t, repo.SetItem(ctx, user, cart.Item{ProductID: 1, Quantity: 1}))

		first, items := failedCheckout(t, repo)
		assert.Len(t, items, 1)
		retry, _ := failedCheckout(t, repo)
		assert.Equal(t, first, retry)

		require.NoError(t, repo.SetItem(ctx, user, cart.Item{ProductID: 1, Quantity: 2}))
		changed, _ := failedCheckout(t, repo)
		assert.NotEqual(t, first, changed)
	})

	t.Run("parallel checkouts place one order", func(t *testing.T) {
		repo := newRepository(t)
		require.NoError(t, repo.SetItem(ctx, user, cart.Item{ProductID: 1, Quantity: 1}))

		var (
			mu     sync.Mutex
			placed int
			wg     sync.WaitGroup
		)
		for range parallel {
			wg.Go(func() {
				err := repo.Checkout(ctx, user, func(string, []cart.Item) error {
					mu.Lock()
					defer mu.Unlock()
					placed++
					return nil
				})
				if err != nil {
					assert.ErrorIs(t, err, cart.ErrEmptyCart)
				}
			})
		}
		wg.Wait()

		assert.Equal(t, 1, placed)
		items, err := repo.Items(ctx, user)
		require.NoError(t, err)
		assert.Empty(t, items)
	})
}
