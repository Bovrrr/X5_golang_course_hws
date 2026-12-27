// Package postgres stores orders in PostgreSQL.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"example.com/order-service/internal/order"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

// Create inserts the order, its items and history in one transaction.
func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	key := value.IdempotencyKey
	value.IdempotencyKey = ""
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// NULLIF turns "no key" into NULL, and NULLs never conflict.
		err := tx.QueryRow(ctx,
			`INSERT INTO orders (status, total_price, created_at, idempotency_key)
			 VALUES ($1, $2, $3, NULLIF($4, ''))
			 ON CONFLICT (idempotency_key) DO NOTHING
			 RETURNING id`,
			value.Status, value.TotalPrice, value.CreatedAt, key,
		).Scan(&value.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			value, err = getByKey(ctx, tx, key)
			return err
		}
		if err != nil {
			return fmt.Errorf("insert order: %w", err)
		}
		for _, item := range value.Items {
			_, err := tx.Exec(ctx,
				`INSERT INTO order_items (order_id, name, quantity, price) VALUES ($1, $2, $3, $4)`,
				value.ID, item.Name, item.Quantity, item.Price)
			if err != nil {
				return fmt.Errorf("insert item: %w", err)
			}
		}
		return insertHistory(ctx, tx, value.ID, value.History)
	})
	if err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	var found order.Order
	err := r.readSnapshot(ctx, func(tx pgx.Tx) error {
		var err error
		found, err = getOrder(ctx, tx, id, "")
		return err
	})
	return found, err
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	var orders []order.Order
	err := r.readSnapshot(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, status, total_price, created_at FROM orders ORDER BY id`)
		if err != nil {
			return fmt.Errorf("select orders: %w", err)
		}
		orders, err = pgx.CollectRows(rows, scanOrder)
		if err != nil {
			return fmt.Errorf("read orders: %w", err)
		}
		return loadDetails(ctx, tx, orders)
	})
	return orders, err
}

// Update locks the order row until the transaction ends. A concurrent Update of
// the same order waits and then sees the already changed status.
func (r *OrderRepository) Update(ctx context.Context, id int64, change func(*order.Order) error) (order.Order, error) {
	var updated order.Order
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		current, err := getOrder(ctx, tx, id, " FOR UPDATE")
		if err != nil {
			return err
		}
		stored := len(current.History)
		if err := change(&current); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE orders SET status = $1 WHERE id = $2`, current.Status, id); err != nil {
			return fmt.Errorf("update status: %w", err)
		}
		updated = current
		return insertHistory(ctx, tx, id, current.History[stored:])
	})
	if err != nil {
		return order.Order{}, err
	}
	return updated, nil
}

// readSnapshot runs several SELECTs against one consistent state of the database.
func (r *OrderRepository) readSnapshot(ctx context.Context, read func(pgx.Tx) error) error {
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, r.pool, options, read)
}

// getByKey returns the order that was created with the idempotency key.
func getByKey(ctx context.Context, tx pgx.Tx, key string) (order.Order, error) {
	var id int64
	if err := tx.QueryRow(ctx, `SELECT id FROM orders WHERE idempotency_key = $1`, key).Scan(&id); err != nil {
		return order.Order{}, fmt.Errorf("select by idempotency key: %w", err)
	}
	return getOrder(ctx, tx, id, "")
}

// getOrder reads one order; lock is appended to the query of the order row.
func getOrder(ctx context.Context, tx pgx.Tx, id int64, lock string) (order.Order, error) {
	rows, err := tx.Query(ctx, `SELECT id, status, total_price, created_at FROM orders WHERE id = $1`+lock, id)
	if err != nil {
		return order.Order{}, fmt.Errorf("select order: %w", err)
	}
	found, err := pgx.CollectExactlyOneRow(rows, scanOrder)
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("read order: %w", err)
	}

	orders := []order.Order{found}
	if err := loadDetails(ctx, tx, orders); err != nil {
		return order.Order{}, err
	}
	return orders[0], nil
}

func scanOrder(row pgx.CollectableRow) (order.Order, error) {
	var o order.Order
	err := row.Scan(&o.ID, &o.Status, &o.TotalPrice, &o.CreatedAt)
	o.CreatedAt = o.CreatedAt.UTC()
	return o, err
}

// loadDetails fills items and history of all orders with two queries, not two per order.
func loadDetails(ctx context.Context, tx pgx.Tx, orders []order.Order) error {
	ids := make([]int64, len(orders))
	byID := make(map[int64]*order.Order, len(orders))
	for i := range orders {
		ids[i] = orders[i].ID
		byID[orders[i].ID] = &orders[i]
	}

	var (
		orderID int64
		item    order.Item
		change  order.StatusChange
	)

	rows, err := tx.Query(ctx,
		`SELECT order_id, name, quantity, price FROM order_items WHERE order_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return fmt.Errorf("select items: %w", err)
	}
	_, err = pgx.ForEachRow(rows, []any{&orderID, &item.Name, &item.Quantity, &item.Price}, func() error {
		byID[orderID].Items = append(byID[orderID].Items, item)
		return nil
	})
	if err != nil {
		return fmt.Errorf("read items: %w", err)
	}

	rows, err = tx.Query(ctx,
		`SELECT order_id, status, changed_at FROM order_status_history WHERE order_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return fmt.Errorf("select history: %w", err)
	}
	_, err = pgx.ForEachRow(rows, []any{&orderID, &change.Status, &change.ChangedAt}, func() error {
		change.ChangedAt = change.ChangedAt.UTC()
		byID[orderID].History = append(byID[orderID].History, change)
		return nil
	})
	if err != nil {
		return fmt.Errorf("read history: %w", err)
	}
	return nil
}

func insertHistory(ctx context.Context, tx pgx.Tx, orderID int64, changes []order.StatusChange) error {
	for _, change := range changes {
		_, err := tx.Exec(ctx,
			`INSERT INTO order_status_history (order_id, status, changed_at) VALUES ($1, $2, $3)`,
			orderID, change.Status, change.ChangedAt)
		if err != nil {
			return fmt.Errorf("insert history: %w", err)
		}
	}
	return nil
}
