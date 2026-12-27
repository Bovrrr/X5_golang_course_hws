package postgres

import (
	"context"
	"errors"
	"fmt"

	"example.com/order-service/internal/cart"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CartRepository struct {
	pool *pgxpool.Pool
}

func NewCartRepository(pool *pgxpool.Pool) *CartRepository {
	return &CartRepository{pool: pool}
}

// querier is implemented by both a pool and a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (r *CartRepository) Items(ctx context.Context, userID string) ([]cart.Item, error) {
	return cartItems(ctx, r.pool, userID)
}

func (r *CartRepository) SetItem(ctx context.Context, userID string, item cart.Item) error {
	return r.change(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO cart_items (user_id, product_id, quantity) VALUES ($1, $2, $3)
			 ON CONFLICT (user_id, product_id) DO UPDATE SET quantity = EXCLUDED.quantity`,
			userID, item.ProductID, item.Quantity)
		return err
	})
}

func (r *CartRepository) RemoveItem(ctx context.Context, userID string, productID int64) error {
	return r.change(ctx, userID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`DELETE FROM cart_items WHERE user_id = $1 AND product_id = $2`, userID, productID)
		return err
	})
}

// change locks the cart row, gives the cart a new checkout key and applies edit.
func (r *CartRepository) change(ctx context.Context, userID string, edit func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO carts (user_id) VALUES ($1)
			 ON CONFLICT (user_id) DO UPDATE SET checkout_key = gen_random_uuid()::text`,
			userID)
		if err != nil {
			return err
		}
		return edit(tx)
	})
	if err != nil {
		return fmt.Errorf("change cart: %w", err)
	}
	return nil
}

// Checkout keeps the cart row locked while place runs, so the cart cannot change
// and a second checkout waits. If the commit fails after place succeeded, the key
// is unchanged and the retry gets the same order.
func (r *CartRepository) Checkout(ctx context.Context, userID string, place func(string, []cart.Item) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var key string
		err := tx.QueryRow(ctx,
			`SELECT checkout_key FROM carts WHERE user_id = $1 FOR UPDATE`, userID).Scan(&key)
		if errors.Is(err, pgx.ErrNoRows) {
			return cart.ErrEmptyCart
		}
		if err != nil {
			return fmt.Errorf("lock cart: %w", err)
		}
		items, err := cartItems(ctx, tx, userID)
		if err != nil {
			return err
		}
		if err := place(key, items); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM carts WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("empty cart: %w", err)
		}
		return nil
	})
}

func cartItems(ctx context.Context, q querier, userID string) ([]cart.Item, error) {
	rows, err := q.Query(ctx,
		`SELECT product_id, quantity FROM cart_items WHERE user_id = $1 ORDER BY product_id`, userID)
	if err != nil {
		return nil, fmt.Errorf("select cart items: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[cart.Item])
	if err != nil {
		return nil, fmt.Errorf("read cart items: %w", err)
	}
	return items, nil
}
