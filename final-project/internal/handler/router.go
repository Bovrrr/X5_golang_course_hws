// Package handler is the HTTP side of the gateway.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/cart"
	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/grpcapi"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/requestid"
	"example.com/order-service/internal/rpc"
	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

// Services are the backends behind the gateway.
type Services struct {
	Orders  grpcapi.Orders
	Catalog grpcapi.Catalog
	Carts   grpcapi.Carts
	// Ready reports whether all backends answer.
	Ready func(ctx context.Context) error
}

type Authenticator interface {
	Issue(login, password string) (string, error)
	Verify(token string) (string, error)
}

// maxBodyBytes limits the size of a request body.
const maxBodyBytes = 1 << 20

type Handler struct {
	services      Services
	authenticator Authenticator
	logger        *slog.Logger
}

func NewRouter(services Services, authenticator Authenticator, logger *slog.Logger) http.Handler {
	h := &Handler{services: services, authenticator: authenticator, logger: logger}
	router := chi.NewRouter()
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))

	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "route not found", Code: "NOT_FOUND"})
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed", Code: "METHOD_NOT_ALLOWED"})
	})

	router.Get("/health", h.health)
	router.Get("/swagger/*", httpSwagger.WrapHandler)
	router.Post("/api/v1/auth/token", h.issueToken)
	router.Route("/api/v1/products", func(r chi.Router) {
		r.Use(authMiddleware(authenticator))
		r.Post("/", h.createProduct)
		r.Get("/", h.listProducts)
		r.Get("/{id}", h.getProduct)
	})
	router.Route("/api/v1/cart", func(r chi.Router) {
		r.Use(authMiddleware(authenticator))
		r.Get("/", h.getCart)
		r.Put("/items/{id}", h.setCartItem)
		r.Delete("/items/{id}", h.removeCartItem)
		r.Post("/checkout", h.checkout)
	})
	router.Route("/api/v1/orders", func(r chi.Router) {
		r.Use(authMiddleware(authenticator))
		r.Post("/", h.createOrder)
		r.Get("/", h.listOrders)
		r.Get("/{id}", h.getOrder)
		r.Patch("/{id}/status", h.updateStatus)
		r.Get("/{id}/history", h.history)
	})

	return router
}

// health godoc
//
//	@Summary	Health of the gateway and of the services behind it
//	@Tags		health
//	@Produce	json
//	@Success	200	{object}	map[string]string
//	@Failure	503	{object}	errorResponse
//	@Router		/health [get]
func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	err := h.services.Ready(r.Context())
	h.respond(w, r, http.StatusOK, map[string]string{"status": "ok"}, err)
}

type tokenInput struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type tokenResponse struct {
	Token string `json:"token"`
}

// issueToken godoc
//
//	@Summary	Get an access token
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		credentials	body		tokenInput	true	"Login and password"
//	@Success	200			{object}	tokenResponse
//	@Failure	400			{object}	errorResponse	"Invalid JSON"
//	@Failure	401			{object}	errorResponse	"Wrong login or password"
//	@Failure	500			{object}	errorResponse
//	@Router		/api/v1/auth/token [post]
func (h *Handler) issueToken(w http.ResponseWriter, r *http.Request) {
	var input tokenInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errInvalidJSON)
		return
	}

	token, err := h.authenticator.Issue(input.Login, input.Password)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{Token: token})
}

// createOrder godoc
//
//	@Summary	Create an order
//	@Tags		orders
//	@Security	BearerAuth
//	@Accept		json
//	@Produce	json
//	@Param		order	body		order.CreateOrderInput	true	"Order items"
//	@Success	201		{object}	order.Order
//	@Failure	400		{object}	errorResponse	"Invalid JSON or order items"
//	@Failure	500		{object}	errorResponse
//	@Router		/api/v1/orders [post]
func (h *Handler) createOrder(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errInvalidJSON)
		return
	}

	created, err := h.services.Orders.Create(r.Context(), input)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// listOrders godoc
//
//	@Summary	List orders
//	@Tags		orders
//	@Security	BearerAuth
//	@Produce	json
//	@Success	200	{array}		order.Order
//	@Failure	500	{object}	errorResponse
//	@Router		/api/v1/orders [get]
func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.services.Orders.List(r.Context())
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orders)
}

// getOrder godoc
//
//	@Summary	Get an order by ID
//	@Tags		orders
//	@Security	BearerAuth
//	@Produce	json
//	@Param		id	path		int	true	"Order ID"
//	@Success	200	{object}	order.Order
//	@Failure	400	{object}	errorResponse	"Invalid order ID"
//	@Failure	404	{object}	errorResponse	"Order not found"
//	@Failure	500	{object}	errorResponse
//	@Router		/api/v1/orders/{id} [get]
func (h *Handler) getOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	found, err := h.services.Orders.GetByID(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, found)
}

// updateStatus godoc
//
//	@Summary		Change order status
//	@Description	Allowed: new→processing, new→cancelled, processing→completed, processing→cancelled.
//	@Tags			orders
//	@Security		BearerAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int						true	"Order ID"
//	@Param			status	body		order.UpdateStatusInput	true	"New status"
//	@Success		200		{object}	order.Order
//	@Failure		400		{object}	errorResponse	"Invalid JSON, ID or status"
//	@Failure		404		{object}	errorResponse	"Order not found"
//	@Failure		409		{object}	errorResponse	"Status transition is not allowed"
//	@Failure		500		{object}	errorResponse
//	@Router			/api/v1/orders/{id}/status [patch]
func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var input order.UpdateStatusInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errInvalidJSON)
		return
	}

	updated, err := h.services.Orders.UpdateStatus(r.Context(), id, input.Status)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// history godoc
//
//	@Summary	Get an order history by ID
//	@Tags		orders
//	@Security	BearerAuth
//	@Produce	json
//	@Param		id	path		int	true	"Order ID"
//	@Success	200	{array}		order.StatusChange
//	@Failure	400	{object}	errorResponse	"Invalid order ID"
//	@Failure	404	{object}	errorResponse	"Order not found"
//	@Failure	500	{object}	errorResponse
//	@Router		/api/v1/orders/{id}/history [get]
func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	changes, err := h.services.Orders.History(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, changes)
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

var (
	errInvalidJSON = errorResponse{Error: "request body is not valid JSON", Code: "INVALID_JSON"}
	errInvalidID   = errorResponse{Error: "id must be a positive integer", Code: "INVALID_ID"}
	errInternal    = errorResponse{Error: "internal server error", Code: "INTERNAL_ERROR"}

	errUnauthorized = errorResponse{Error: "a valid bearer token is required", Code: "UNAUTHORIZED"}
)

// mapError converts a service error into an HTTP status and a safe client response.
func mapError(err error) (int, errorResponse) {
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		return http.StatusUnauthorized, errorResponse{Error: "login or password is wrong", Code: "INVALID_CREDENTIALS"}
	case errors.Is(err, rpc.ErrUnavailable):
		return http.StatusServiceUnavailable, errorResponse{Error: "service is temporarily unavailable", Code: "SERVICE_UNAVAILABLE"}
	case errors.Is(err, catalog.ErrProductNotFound):
		return http.StatusNotFound, errorResponse{Error: "product not found", Code: "PRODUCT_NOT_FOUND"}
	case errors.Is(err, catalog.ErrInvalidProduct):
		return http.StatusBadRequest, errorResponse{Error: "product is invalid", Code: "INVALID_PRODUCT"}
	case errors.Is(err, cart.ErrInvalidItem):
		return http.StatusBadRequest, errorResponse{Error: "cart item is invalid", Code: "INVALID_CART_ITEM"}
	case errors.Is(err, cart.ErrEmptyCart):
		return http.StatusConflict, errorResponse{Error: "cart is empty", Code: "EMPTY_CART"}
	case errors.Is(err, order.ErrOrderNotFound):
		return http.StatusNotFound, errorResponse{Error: "order not found", Code: "ORDER_NOT_FOUND"}
	case errors.Is(err, order.ErrInvalidOrder):
		return http.StatusBadRequest, errorResponse{Error: "order items are invalid", Code: "INVALID_ORDER"}
	case errors.Is(err, order.ErrInvalidStatus):
		return http.StatusBadRequest, errorResponse{Error: "status is invalid", Code: "INVALID_STATUS"}
	case errors.Is(err, order.ErrInvalidStatusTransition):
		return http.StatusConflict, errorResponse{Error: "status transition is not allowed", Code: "INVALID_STATUS_TRANSITION"}
	default:
		return http.StatusInternalServerError, errInternal
	}
}

// respond writes the value, or the error if there is one.
func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, value any, err error) {
	if err != nil {
		h.writeServiceError(w, r, err)
		return
	}
	writeJSON(w, status, value)
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	status, body := mapError(err)
	if status == http.StatusInternalServerError {
		h.logger.Error("unexpected service error",
			slog.String("error", err.Error()), slog.String("request_id", requestid.From(r.Context())))
	}
	writeJSON(w, status, body)
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, errInvalidID)
		return 0, false
	}
	return id, true
}

// decodeJSON reads exactly one JSON value of a limited size from the body.
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after the JSON value")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
