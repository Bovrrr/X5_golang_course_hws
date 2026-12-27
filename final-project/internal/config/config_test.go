package config_test

import (
	"testing"
	"time"

	"example.com/order-service/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var valid = map[string]string{
	"DATABASE_URL":  "postgres://localhost/orders",
	"JWT_SECRET":    "test-secret-that-is-at-least-32-bytes",
	"AUTH_LOGIN":    "demo",
	"AUTH_PASSWORD": "demo-password",
	"ORDERS_ADDR":   "orders:9090",
	"CATALOG_ADDR":  "catalog:9090",
	"CART_ADDR":     "cart:9090",
}

// with returns a getenv of the valid environment with one variable replaced.
func with(key, value string) func(string) string {
	return func(name string) string {
		if name == key {
			return value
		}
		return valid[name]
	}
}

func TestLoadGateway(t *testing.T) {
	cfg, err := config.LoadGateway(with("", ""))
	require.NoError(t, err)
	assert.Equal(t, ":8080", cfg.HTTPAddr)
	assert.Equal(t, time.Hour, cfg.TokenTTL)

	for _, tt := range []struct{ key, value string }{
		{"JWT_SECRET", "short"},
		{"AUTH_LOGIN", ""},
		{"AUTH_PASSWORD", ""},
		{"ORDERS_ADDR", ""},
		{"JWT_TTL", "soon"},
		{"JWT_TTL", "-1h"},
	} {
		_, err := config.LoadGateway(with(tt.key, tt.value))
		assert.ErrorContains(t, err, tt.key)
	}
}

func TestLoadServices(t *testing.T) {
	service, err := config.LoadService(with("", ""))
	require.NoError(t, err)
	assert.Equal(t, ":9090", service.GRPCAddr)

	_, err = config.LoadService(with("DATABASE_URL", ""))
	assert.ErrorContains(t, err, "DATABASE_URL")

	cart, err := config.LoadCart(with("", ""))
	require.NoError(t, err)
	assert.Equal(t, "catalog:9090", cart.CatalogAddr)

	_, err = config.LoadCart(with("CATALOG_ADDR", ""))
	assert.ErrorContains(t, err, "CATALOG_ADDR")
}
