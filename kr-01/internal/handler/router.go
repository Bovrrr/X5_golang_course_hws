package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Handler struct {
	service OrderService
	logger  *slog.Logger
}

func NewRouter(service OrderService, logger *slog.Logger) http.Handler {
	h := &Handler{service: service, logger: logger}
	router := chi.NewRouter()
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))

	router.Get("/health", h.health)
	router.Get("/swagger/*", httpSwagger.WrapHandler)
	router.Route("/api/v1/orders", func(r chi.Router) {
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
//	@Summary	Service health check
//	@Tags		health
//	@Produce	json
//	@Success	200	{object}	map[string]string
//	@Router		/health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// createOrder godoc
//
//	@Summary	Create an order
//	@Tags		orders
//	@Accept		json
//	@Produce	json
//	@Param		order	body		order.CreateOrderInput	true	"Order items"
//	@Success	201		{object}	order.Order
//	@Failure	400		{object}	errorResponse	"Invalid JSON or order items"
//	@Failure	500		{object}	errorResponse
//	@Router		/api/v1/orders [post]
func (h *Handler) createOrder(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errInvalidJSON)
		return
	}

	created, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

// listOrders godoc
//
//	@Summary	List orders
//	@Tags		orders
//	@Produce	json
//	@Success	200	{array}		order.Order
//	@Failure	500	{object}	errorResponse
//	@Router		/api/v1/orders [get]
func (h *Handler) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := h.service.List(r.Context())
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, orders)
}

// getOrder godoc
//
//	@Summary	Get an order by ID
//	@Tags		orders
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

	found, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, found)
}

// updateStatus godoc
//
//	@Summary		Change order status
//	@Description	Allowed: new→processing, new→cancelled, processing→completed, processing→cancelled.
//	@Tags			orders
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
	if err := decodeJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errInvalidJSON)
		return
	}

	updated, err := h.service.UpdateStatus(r.Context(), id, input.Status)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// history godoc
//
//	@Summary	Get an order history by ID
//	@Tags		orders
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

	changes, err := h.service.History(r.Context(), id)
	if err != nil {
		h.writeServiceError(w, err)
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
	errInvalidID   = errorResponse{Error: "order id must be a positive integer", Code: "INVALID_ID"}
	errInternal    = errorResponse{Error: "internal server error", Code: "INTERNAL_ERROR"}
)

// mapError converts a service error into an HTTP status and a safe client response.
func mapError(err error) (int, errorResponse) {
	switch {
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

func (h *Handler) writeServiceError(w http.ResponseWriter, err error) {
	status, body := mapError(err)
	if status == http.StatusInternalServerError {
		h.logger.Error("unexpected service error", slog.String("error", err.Error()))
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

func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
