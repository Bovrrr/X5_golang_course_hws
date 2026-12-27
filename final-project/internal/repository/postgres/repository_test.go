package postgres_test

import (
	"context"
	"io/fs"
	"os"
	"testing"

	"example.com/order-service/internal/cart"
	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/repository/repotest"
	"example.com/order-service/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// The integration tests need disposable databases orders_test, catalog_test and
// cart_test: they delete all rows. Run them with: make test-integration
func database(t *testing.T, variable string, schema fs.FS) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(variable)
	if url == "" {
		t.Skip(variable + " is not set")
	}
	pool, err := postgres.Connect(context.Background(), url, schema)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func truncate(t *testing.T, pool *pgxpool.Pool, tables string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), "TRUNCATE "+tables+" RESTART IDENTITY CASCADE")
	require.NoError(t, err)
}

func TestOrderRepository(t *testing.T) {
	pool := database(t, "TEST_ORDERS_DATABASE_URL", migrations.Orders())
	repotest.Orders(t, func(t *testing.T) order.Repository {
		truncate(t, pool, "orders")
		return postgres.NewOrderRepository(pool)
	})
}

func TestCatalogRepository(t *testing.T) {
	pool := database(t, "TEST_CATALOG_DATABASE_URL", migrations.Catalog())
	repotest.Catalog(t, func(t *testing.T) catalog.Repository {
		truncate(t, pool, "products")
		return postgres.NewCatalogRepository(pool)
	})
}

func TestCartRepository(t *testing.T) {
	pool := database(t, "TEST_CART_DATABASE_URL", migrations.Cart())
	repotest.Cart(t, func(t *testing.T) cart.Repository {
		truncate(t, pool, "carts")
		return postgres.NewCartRepository(pool)
	})
}
