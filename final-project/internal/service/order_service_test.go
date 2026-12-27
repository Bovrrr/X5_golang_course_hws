package service_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
)

// fakeRepository is an in-test implementation of order.Repository.
// Setting err makes every method fail with it.
type fakeRepository struct {
	orders []order.Order
	err    error
}

func (f *fakeRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	if f.err != nil {
		return order.Order{}, f.err
	}
	value.ID = int64(len(f.orders) + 1)
	f.orders = append(f.orders, value)
	return value, nil
}

func (f *fakeRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	if f.err != nil {
		return order.Order{}, f.err
	}
	for _, o := range f.orders {
		if o.ID == id {
			return o, nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

func (f *fakeRepository) List(_ context.Context) ([]order.Order, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.orders, nil
}

func (f *fakeRepository) Update(_ context.Context, id int64, change func(*order.Order) error) (order.Order, error) {
	if f.err != nil {
		return order.Order{}, f.err
	}
	for i := range f.orders {
		if f.orders[i].ID != id {
			continue
		}
		updated := f.orders[i]
		if err := change(&updated); err != nil {
			return order.Order{}, err
		}
		f.orders[i] = updated
		return updated, nil
	}
	return order.Order{}, order.ErrOrderNotFound
}

var startTime = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// stepClock returns a clock that moves one minute forward on every call.
func stepClock() func() time.Time {
	current := startTime
	return func() time.Time {
		current = current.Add(time.Minute)
		return current
	}
}

func newService() (*service.OrderService, *fakeRepository) {
	repo := &fakeRepository{}
	return service.NewOrderService(repo, stepClock()), repo
}

func validInput() order.CreateOrderInput {
	return order.CreateOrderInput{Items: []order.Item{{Name: "Keyboard", Quantity: 1, Price: 500000}}}
}

func TestCreate(t *testing.T) {
	tests := []struct {
		name      string
		items     []order.Item
		wantTotal int64
		wantErr   error
	}{
		{
			name:      "single item",
			items:     []order.Item{{Name: "Keyboard", Quantity: 1, Price: 500000}},
			wantTotal: 500000,
		},
		{
			name: "total of several items",
			items: []order.Item{
				{Name: "Mouse", Quantity: 2, Price: 100},
				{Name: "Pad", Quantity: 3, Price: 50},
			},
			wantTotal: 350,
		},
		{
			name:    "no items",
			items:   []order.Item{},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "no name of item",
			items:   []order.Item{{Name: "", Quantity: 2, Price: 10}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "quantity zero",
			items:   []order.Item{{Name: "Apple", Quantity: 0, Price: 5000}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "quantity negative",
			items:   []order.Item{{Name: "Apple", Quantity: -1, Price: 5000}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "price zero",
			items:   []order.Item{{Name: "Banana", Quantity: 13, Price: 0}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "price negative",
			items:   []order.Item{{Name: "Banana", Quantity: 1, Price: -10}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "total overflows int64",
			items:   []order.Item{{Name: "Gold", Quantity: 2, Price: math.MaxInt64}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "quantity does not fit the database column",
			items:   []order.Item{{Name: "Sand", Quantity: math.MaxInt32 + 1, Price: 1}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name:    "zero byte in name",
			items:   []order.Item{{Name: "a\x00b", Quantity: 1, Price: 1}},
			wantErr: order.ErrInvalidOrder,
		},
		{
			name: "one invalid item among valid ones",
			items: []order.Item{
				{Name: "Mouse", Quantity: 1, Price: 100},
				{Name: "", Quantity: 1, Price: 100},
			},
			wantErr: order.ErrInvalidOrder,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newService()

			got, err := svc.Create(context.Background(), order.CreateOrderInput{Items: tt.items})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, int64(1), got.ID)
			assert.Equal(t, tt.wantTotal, got.TotalPrice)
			assert.Equal(t, order.StatusNew, got.Status)
			assert.Equal(t, startTime.Add(time.Minute), got.CreatedAt)
			require.Len(t, got.History, 1)
			assert.Equal(t, order.StatusNew, got.History[0].Status)
		})
	}
}

func TestCreateRepositoryError(t *testing.T) {
	svc, repo := newService()
	repo.err = errors.New("storage is down")

	_, err := svc.Create(context.Background(), validInput())

	require.ErrorIs(t, err, repo.err)
}

func TestGetByID(t *testing.T) {
	tests := []struct {
		name    string
		id      int64
		wantErr error
	}{
		{name: "existing order", id: 1},
		{name: "missing order", id: 42, wantErr: order.ErrOrderNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newService()
			created, err := svc.Create(context.Background(), validInput())
			require.NoError(t, err)

			got, err := svc.GetByID(context.Background(), tt.id)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, created, got)
		})
	}
}

func TestList(t *testing.T) {
	tests := []struct {
		name      string
		createN   int
		wantCount int
	}{
		{name: "no orders", createN: 0, wantCount: 0},
		{name: "two orders", createN: 2, wantCount: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newService()
			for range tt.createN {
				_, err := svc.Create(context.Background(), validInput())
				require.NoError(t, err)
			}

			got, err := svc.List(context.Background())

			require.NoError(t, err)
			assert.Len(t, got, tt.wantCount)
		})
	}
}

func TestUpdateStatus(t *testing.T) {
	tests := []struct {
		name    string
		path    []order.Status // transitions applied before the checked one
		id      int64
		to      order.Status
		wantErr error
	}{
		{name: "new to processing", to: order.StatusProcessing},
		{name: "new to cancelled", to: order.StatusCancelled},
		{name: "processing to completed", path: []order.Status{order.StatusProcessing}, to: order.StatusCompleted},
		{name: "processing to cancelled", path: []order.Status{order.StatusProcessing}, to: order.StatusCancelled},
		{name: "new to completed is not allowed", to: order.StatusCompleted, wantErr: order.ErrInvalidStatusTransition},
		{name: "processing back to new is not allowed", path: []order.Status{order.StatusProcessing}, to: order.StatusNew, wantErr: order.ErrInvalidStatusTransition},
		{name: "completed is final", path: []order.Status{order.StatusProcessing, order.StatusCompleted}, to: order.StatusCancelled, wantErr: order.ErrInvalidStatusTransition},
		{name: "cancelled is final", path: []order.Status{order.StatusCancelled}, to: order.StatusProcessing, wantErr: order.ErrInvalidStatusTransition},
		{name: "unknown status", to: order.Status("shipped"), wantErr: order.ErrInvalidStatus},
		{name: "missing order", id: 42, to: order.StatusProcessing, wantErr: order.ErrOrderNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			svc, _ := newService()
			created, err := svc.Create(ctx, validInput())
			require.NoError(t, err)
			for _, step := range tt.path {
				_, err := svc.UpdateStatus(ctx, created.ID, step)
				require.NoError(t, err)
			}
			id := created.ID
			if tt.id != 0 {
				id = tt.id
			}

			got, err := svc.UpdateStatus(ctx, id, tt.to)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.to, got.Status)
			require.Len(t, got.History, len(tt.path)+2)
			assert.Equal(t, tt.to, got.History[len(got.History)-1].Status)
		})
	}
}

func TestHistory(t *testing.T) {
	ctx := context.Background()
	svc, _ := newService()
	created, err := svc.Create(ctx, validInput())
	require.NoError(t, err)
	_, err = svc.UpdateStatus(ctx, created.ID, order.StatusProcessing)
	require.NoError(t, err)
	_, err = svc.UpdateStatus(ctx, created.ID, order.StatusCompleted)
	require.NoError(t, err)

	got, err := svc.History(ctx, created.ID)

	require.NoError(t, err)
	want := []order.StatusChange{
		{Status: order.StatusNew, ChangedAt: startTime.Add(1 * time.Minute)},
		{Status: order.StatusProcessing, ChangedAt: startTime.Add(2 * time.Minute)},
		{Status: order.StatusCompleted, ChangedAt: startTime.Add(3 * time.Minute)},
	}
	assert.Equal(t, want, got)
}

func TestHistoryMissingOrder(t *testing.T) {
	svc, _ := newService()

	_, err := svc.History(context.Background(), 42)

	require.ErrorIs(t, err, order.ErrOrderNotFound)
}
