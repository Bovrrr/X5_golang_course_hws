package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/rpc"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"
)

const (
	login    = "demo"
	password = "demo-password"
	secret   = "test-secret-that-is-at-least-32-bytes"
	items    = `{"items":[{"name":"Keyboard","quantity":2,"price":500000}]}`
)

type api struct {
	router http.Handler
	token  string
}

// serve starts a gRPC server in memory and returns a connection to it.
func serve(t *testing.T, register func(*grpc.Server)) *grpc.ClientConn {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	server := rpc.NewServer(quiet())
	register(server)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	conn, err := rpc.Dial("passthrough:///bufconn", grpc.WithContextDialer(
		func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func quiet() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

// newAPI wires the whole system: the HTTP router calls three gRPC servers with
// the real services. Only the databases are replaced with memory.
func newAPI(t *testing.T) api {
	t.Helper()
	orders := serve(t, func(s *grpc.Server) {
		grpcapi.RegisterOrders(s, service.NewOrderService(memory.NewOrderRepository(), time.Now))
	})
	catalog := serve(t, func(s *grpc.Server) {
		grpcapi.RegisterCatalog(s, service.NewCatalogService(memory.NewCatalogRepository(), time.Now))
	})
	carts := serve(t, func(s *grpc.Server) {
		grpcapi.RegisterCarts(s, service.NewCartService(memory.NewCartRepository(),
			grpcapi.NewCatalogClient(catalog), grpcapi.NewOrderClient(orders)))
	})

	authenticator := auth.New(login, password, secret, time.Hour, time.Now)
	token, err := authenticator.Issue(login, password)
	require.NoError(t, err)
	router := handler.NewRouter(handler.Services{
		Orders:  grpcapi.NewOrderClient(orders),
		Catalog: grpcapi.NewCatalogClient(catalog),
		Carts:   grpcapi.NewCartClient(carts),
		Ready:   rpc.Ready(orders, catalog, carts),
	}, authenticator, quiet())
	return api{router: router, token: token}
}

func (a api) call(method, path, body, token string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	a.router.ServeHTTP(response, request)
	return response
}

func TestOrderScenario(t *testing.T) {
	a := newAPI(t)

	response := a.call(http.MethodPost, "/api/v1/orders", items, a.token)
	require.Equal(t, http.StatusCreated, response.Code)
	var created order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &created))
	assert.Equal(t, int64(1), created.ID)
	assert.Equal(t, int64(1000000), created.TotalPrice)
	assert.Equal(t, order.StatusNew, created.Status)

	response = a.call(http.MethodPatch, "/api/v1/orders/1/status", `{"status":"processing"}`, a.token)
	require.Equal(t, http.StatusOK, response.Code)

	response = a.call(http.MethodGet, "/api/v1/orders/1", "", a.token)
	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), `"status":"processing"`)

	response = a.call(http.MethodGet, "/api/v1/orders", "", a.token)
	require.Equal(t, http.StatusOK, response.Code)
	var all []order.Order
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &all))
	assert.Len(t, all, 1)

	response = a.call(http.MethodGet, "/api/v1/orders/1/history", "", a.token)
	require.Equal(t, http.StatusOK, response.Code)
	var history []order.StatusChange
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &history))
	require.Len(t, history, 2)
	assert.Equal(t, order.StatusProcessing, history[1].Status)
}

func TestCartScenario(t *testing.T) {
	a := newAPI(t)

	response := a.call(http.MethodPost, "/api/v1/products", `{"name":"Keyboard","price":500000}`, a.token)
	require.Equal(t, http.StatusCreated, response.Code)

	response = a.call(http.MethodPut, "/api/v1/cart/items/1", `{"quantity":2}`, a.token)
	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), `"total_price":1000000`)

	response = a.call(http.MethodPost, "/api/v1/cart/checkout", "", a.token)
	require.Equal(t, http.StatusCreated, response.Code)
	assert.Contains(t, response.Body.String(), `"total_price":1000000`)

	response = a.call(http.MethodGet, "/api/v1/cart", "", a.token)
	assert.Contains(t, response.Body.String(), `"items":[]`)

	response = a.call(http.MethodGet, "/api/v1/orders/1/history", "", a.token)
	assert.Contains(t, response.Body.String(), `"status":"new"`)
}

func TestEmptyListsAreArrays(t *testing.T) {
	a := newAPI(t)

	for _, path := range []string{"/api/v1/orders", "/api/v1/products"} {
		assert.Equal(t, "[]\n", a.call(http.MethodGet, path, "", a.token).Body.String())
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		wantCode int
		wantErr  string
	}{
		{"broken JSON", http.MethodPost, "/api/v1/orders", `{`, 400, "INVALID_JSON"},
		{"unknown field", http.MethodPost, "/api/v1/orders", `{"x":1}`, 400, "INVALID_JSON"},
		{"data after JSON", http.MethodPost, "/api/v1/orders", items + ` garbage`, 400, "INVALID_JSON"},
		{"empty order", http.MethodPost, "/api/v1/orders", `{"items":[]}`, 400, "INVALID_ORDER"},
		{"bad id", http.MethodGet, "/api/v1/orders/abc", "", 400, "INVALID_ID"},
		{"missing order", http.MethodGet, "/api/v1/orders/42", "", 404, "ORDER_NOT_FOUND"},
		{"missing order history", http.MethodGet, "/api/v1/orders/42/history", "", 404, "ORDER_NOT_FOUND"},
		{"unknown status", http.MethodPatch, "/api/v1/orders/1/status", `{"status":"shipped"}`, 400, "INVALID_STATUS"},
		{"forbidden transition", http.MethodPatch, "/api/v1/orders/1/status", `{"status":"completed"}`, 409, "INVALID_STATUS_TRANSITION"},
		{"invalid product", http.MethodPost, "/api/v1/products", `{"name":"","price":1}`, 400, "INVALID_PRODUCT"},
		{"missing product", http.MethodGet, "/api/v1/products/42", "", 404, "PRODUCT_NOT_FOUND"},
		{"unknown product in cart", http.MethodPut, "/api/v1/cart/items/42", `{"quantity":1}`, 404, "PRODUCT_NOT_FOUND"},
		{"zero quantity", http.MethodPut, "/api/v1/cart/items/1", `{"quantity":0}`, 400, "INVALID_CART_ITEM"},
		{"empty cart", http.MethodPost, "/api/v1/cart/checkout", "", 409, "EMPTY_CART"},
		{"quantity beyond int32", http.MethodPost, "/api/v1/orders", `{"items":[{"name":"a","quantity":4294967297,"price":1}]}`, 400, "INVALID_ORDER"},
		{"unknown route", http.MethodGet, "/api/v1/nothing", "", 404, "NOT_FOUND"},
		{"wrong method", http.MethodDelete, "/health", "", 405, "METHOD_NOT_ALLOWED"},
	}

	a := newAPI(t)
	require.Equal(t, http.StatusCreated, a.call(http.MethodPost, "/api/v1/orders", items, a.token).Code)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := a.call(tt.method, tt.path, tt.body, a.token)

			assert.Equal(t, tt.wantCode, response.Code)
			assert.Contains(t, response.Body.String(), `"code":"`+tt.wantErr+`"`)
		})
	}
}

func TestOrdersRequireToken(t *testing.T) {
	a := newAPI(t)
	expired, err := auth.New(login, password, secret, -time.Minute, time.Now).Issue(login, password)
	require.NoError(t, err)
	foreign, err := auth.New(login, password, "another-secret-of-32-bytes-or-more", time.Hour, time.Now).Issue(login, password)
	require.NoError(t, err)

	routes := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/orders"},
		{http.MethodGet, "/api/v1/orders"},
		{http.MethodGet, "/api/v1/orders/1"},
		{http.MethodPatch, "/api/v1/orders/1/status"},
		{http.MethodGet, "/api/v1/orders/1/history"},
	}
	routes = append(routes, []struct{ method, path string }{
		{http.MethodPost, "/api/v1/products"},
		{http.MethodGet, "/api/v1/products"},
		{http.MethodGet, "/api/v1/products/1"},
		{http.MethodGet, "/api/v1/cart"},
		{http.MethodPut, "/api/v1/cart/items/1"},
		{http.MethodDelete, "/api/v1/cart/items/1"},
		{http.MethodPost, "/api/v1/cart/checkout"},
	}...)
	tokens := map[string]string{"no token": "", "garbage": "abc", "expired": expired, "wrong secret": foreign}

	for name, token := range tokens {
		for _, route := range routes {
			t.Run(name+" "+route.method+" "+route.path, func(t *testing.T) {
				response := a.call(route.method, route.path, items, token)

				assert.Equal(t, http.StatusUnauthorized, response.Code)
			})
		}
	}
}

func TestIssueToken(t *testing.T) {
	a := newAPI(t)

	response := a.call(http.MethodPost, "/api/v1/auth/token", `{"login":"demo","password":"demo-password"}`, "")
	require.Equal(t, http.StatusOK, response.Code)
	var body struct{ Token string }
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
	assert.Equal(t, http.StatusOK, a.call(http.MethodGet, "/api/v1/orders", "", body.Token).Code)

	response = a.call(http.MethodPost, "/api/v1/auth/token", `{"login":"demo","password":"wrong"}`, "")
	assert.Equal(t, http.StatusUnauthorized, response.Code)
	assert.Contains(t, response.Body.String(), "INVALID_CREDENTIALS")
}

func TestHealthIsPublic(t *testing.T) {
	response := newAPI(t).call(http.MethodGet, "/health", "", "")

	assert.Equal(t, http.StatusOK, response.Code)
}
