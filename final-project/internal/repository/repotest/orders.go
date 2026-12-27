// Package repotest holds the tests that every implementation of a repository
// must pass, so the in-memory and PostgreSQL ones behave the same.
package repotest

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const parallel = 50

// Orders checks an implementation; newRepository must return an empty repository.
func Orders(t *testing.T, newRepository func(t *testing.T) order.Repository) {
	ctx := context.Background()
	input := order.CreateOrderInput{Items: []order.Item{
		{Name: "Keyboard", Quantity: 2, Price: 500000},
		{Name: "Mouse", Quantity: 1, Price: 100000},
	}}
	newService := func(t *testing.T) *service.OrderService {
		return service.NewOrderService(newRepository(t), time.Now)
	}

	t.Run("stored order is read back unchanged", func(t *testing.T) {
		svc := newService(t)
		created, err := svc.Create(ctx, input)
		require.NoError(t, err)

		found, err := svc.GetByID(ctx, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created, found)

		all, err := svc.List(ctx)
		require.NoError(t, err)
		assert.Equal(t, []order.Order{created}, all)
	})

	t.Run("status change is stored with history", func(t *testing.T) {
		svc := newService(t)
		created, err := svc.Create(ctx, input)
		require.NoError(t, err)

		updated, err := svc.UpdateStatus(ctx, created.ID, order.StatusProcessing)
		require.NoError(t, err)

		found, err := svc.GetByID(ctx, created.ID)
		require.NoError(t, err)
		assert.Equal(t, updated, found)
		require.Len(t, found.History, 2)
		assert.Equal(t, order.StatusProcessing, found.History[1].Status)
	})

	t.Run("rejected change stores nothing", func(t *testing.T) {
		svc := newService(t)
		created, err := svc.Create(ctx, input)
		require.NoError(t, err)

		_, err = svc.UpdateStatus(ctx, created.ID, order.StatusCompleted)
		require.ErrorIs(t, err, order.ErrInvalidStatusTransition)

		found, err := svc.GetByID(ctx, created.ID)
		require.NoError(t, err)
		assert.Equal(t, created, found)
	})

	t.Run("the same idempotency key creates one order", func(t *testing.T) {
		svc := newService(t)
		keyed := input
		keyed.IdempotencyKey = "key-1"
		results := make(chan order.Order, parallel)
		var wg sync.WaitGroup
		for range parallel {
			wg.Go(func() {
				created, err := svc.Create(ctx, keyed)
				assert.NoError(t, err)
				results <- created
			})
		}
		wg.Wait()
		close(results)

		ids := map[int64]bool{}
		for created := range results {
			ids[created.ID] = true
		}
		assert.Len(t, ids, 1)
		all, err := svc.List(ctx)
		require.NoError(t, err)
		assert.Len(t, all, 1)
	})

	t.Run("missing order", func(t *testing.T) {
		svc := newService(t)

		_, err := svc.GetByID(ctx, 42)
		require.ErrorIs(t, err, order.ErrOrderNotFound)
		_, err = svc.UpdateStatus(ctx, 42, order.StatusProcessing)
		require.ErrorIs(t, err, order.ErrOrderNotFound)
	})

	t.Run("parallel creates get different IDs", func(t *testing.T) {
		svc := newService(t)
		var wg sync.WaitGroup
		for range parallel {
			wg.Go(func() {
				_, err := svc.Create(ctx, input)
				assert.NoError(t, err)
			})
		}
		wg.Wait()

		all, err := svc.List(ctx)
		require.NoError(t, err)
		ids := make(map[int64]bool, len(all))
		for _, o := range all {
			ids[o.ID] = true
		}
		assert.Len(t, ids, parallel)
	})

	t.Run("only one of parallel cancellations succeeds", func(t *testing.T) {
		svc := newService(t)
		created, err := svc.Create(ctx, input)
		require.NoError(t, err)

		var succeeded atomic.Int32
		var wg sync.WaitGroup
		for range parallel {
			wg.Go(func() {
				_, err := svc.UpdateStatus(ctx, created.ID, order.StatusCancelled)
				switch {
				case err == nil:
					succeeded.Add(1)
				case !errors.Is(err, order.ErrInvalidStatusTransition):
					t.Errorf("unexpected error: %v", err)
				}
			})
		}
		wg.Wait()

		assert.Equal(t, int32(1), succeeded.Load())
		history, err := svc.History(ctx, created.ID)
		require.NoError(t, err)
		assert.Len(t, history, 2)
	})
}
