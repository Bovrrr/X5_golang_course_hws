package memory_test

import (
	"testing"

	"example.com/order-service/internal/cart"
	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/repository/repotest"
)

func TestOrderRepository(t *testing.T) {
	repotest.Orders(t, func(*testing.T) order.Repository {
		return memory.NewOrderRepository()
	})
}

func TestCatalogRepository(t *testing.T) {
	repotest.Catalog(t, func(*testing.T) catalog.Repository {
		return memory.NewCatalogRepository()
	})
}

func TestCartRepository(t *testing.T) {
	repotest.Cart(t, func(*testing.T) cart.Repository {
		return memory.NewCartRepository()
	})
}
