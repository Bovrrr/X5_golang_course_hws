package postgres

import (
	"context"
	"errors"
	"fmt"

	"example.com/order-service/internal/catalog"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CatalogRepository struct {
	pool *pgxpool.Pool
}

func NewCatalogRepository(pool *pgxpool.Pool) *CatalogRepository {
	return &CatalogRepository{pool: pool}
}

func (r *CatalogRepository) Create(ctx context.Context, value catalog.Product) (catalog.Product, error) {
	err := r.pool.QueryRow(ctx,
		`INSERT INTO products (name, price, created_at) VALUES ($1, $2, $3) RETURNING id`,
		value.Name, value.Price, value.CreatedAt,
	).Scan(&value.ID)
	if err != nil {
		return catalog.Product{}, fmt.Errorf("insert product: %w", err)
	}
	return value, nil
}

func (r *CatalogRepository) GetByID(ctx context.Context, id int64) (catalog.Product, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name, price, created_at FROM products WHERE id = $1`, id)
	if err != nil {
		return catalog.Product{}, fmt.Errorf("select product: %w", err)
	}
	found, err := pgx.CollectExactlyOneRow(rows, scanProduct)
	if errors.Is(err, pgx.ErrNoRows) {
		return catalog.Product{}, catalog.ErrProductNotFound
	}
	if err != nil {
		return catalog.Product{}, fmt.Errorf("read product: %w", err)
	}
	return found, nil
}

func (r *CatalogRepository) List(ctx context.Context, ids []int64) ([]catalog.Product, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, name, price, created_at FROM products
		 WHERE cardinality($1::bigint[]) = 0 OR id = ANY($1) ORDER BY id`,
		append([]int64{}, ids...)) // a nil slice would be sent as NULL
	if err != nil {
		return nil, fmt.Errorf("select products: %w", err)
	}
	products, err := pgx.CollectRows(rows, scanProduct)
	if err != nil {
		return nil, fmt.Errorf("read products: %w", err)
	}
	return products, nil
}

func scanProduct(row pgx.CollectableRow) (catalog.Product, error) {
	var p catalog.Product
	err := row.Scan(&p.ID, &p.Name, &p.Price, &p.CreatedAt)
	p.CreatedAt = p.CreatedAt.UTC()
	return p, err
}
