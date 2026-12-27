package memory

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"sync"

	"example.com/order-service/internal/cart"
)

type CartRepository struct {
	mu      sync.Mutex
	carts   map[string]*storedCart
	lastKey int
}

type storedCart struct {
	key   string
	items map[int64]int64 // product ID to quantity
}

func NewCartRepository() *CartRepository {
	return &CartRepository{carts: make(map[string]*storedCart)}
}

func (r *CartRepository) Items(_ context.Context, userID string) ([]cart.Item, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.items(userID), nil
}

func (r *CartRepository) SetItem(_ context.Context, userID string, item cart.Item) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.change(userID).items[item.ProductID] = item.Quantity
	return nil
}

func (r *CartRepository) RemoveItem(_ context.Context, userID string, productID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.change(userID).items, productID)
	return nil
}

func (r *CartRepository) Checkout(_ context.Context, userID string, place func(string, []cart.Item) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored, ok := r.carts[userID]
	if !ok {
		return cart.ErrEmptyCart
	}
	if err := place(stored.key, r.items(userID)); err != nil {
		return err
	}
	delete(r.carts, userID)
	return nil
}

// change returns the cart of the user with a new checkout key.
func (r *CartRepository) change(userID string) *storedCart {
	stored, ok := r.carts[userID]
	if !ok {
		stored = &storedCart{items: make(map[int64]int64)}
		r.carts[userID] = stored
	}
	r.lastKey++
	stored.key = "cart-" + strconv.Itoa(r.lastKey)
	return stored
}

func (r *CartRepository) items(userID string) []cart.Item {
	result := []cart.Item{}
	if stored, ok := r.carts[userID]; ok {
		for productID, quantity := range stored.items {
			result = append(result, cart.Item{ProductID: productID, Quantity: quantity})
		}
	}
	slices.SortFunc(result, func(a, b cart.Item) int { return cmp.Compare(a.ProductID, b.ProductID) })
	return result
}
