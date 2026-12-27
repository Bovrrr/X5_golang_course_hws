package handler

import (
	"net/http"

	"example.com/order-service/internal/cart"
)

type quantityInput struct {
	Quantity int64 `json:"quantity"`
}

// getCart godoc
//
//	@Summary	Get the cart of the current user
//	@Tags		cart
//	@Security	BearerAuth
//	@Produce	json
//	@Success	200	{object}	cart.Cart
//	@Failure	401	{object}	errorResponse
//	@Failure	503	{object}	errorResponse
//	@Router		/api/v1/cart [get]
func (h *Handler) getCart(w http.ResponseWriter, r *http.Request) {
	found, err := h.services.Carts.Get(r.Context(), userFrom(r.Context()))
	h.respond(w, r, http.StatusOK, found, err)
}

// setCartItem godoc
//
//	@Summary	Put a product into the cart or change its quantity
//	@Tags		cart
//	@Security	BearerAuth
//	@Accept		json
//	@Produce	json
//	@Param		id			path		int				true	"Product ID"
//	@Param		quantity	body		quantityInput	true	"New quantity"
//	@Success	200			{object}	cart.Cart
//	@Failure	400			{object}	errorResponse
//	@Failure	401			{object}	errorResponse
//	@Failure	404			{object}	errorResponse	"Product not found"
//	@Failure	503			{object}	errorResponse
//	@Router		/api/v1/cart/items/{id} [put]
func (h *Handler) setCartItem(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var input quantityInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errInvalidJSON)
		return
	}
	item := cart.Item{ProductID: id, Quantity: input.Quantity}
	updated, err := h.services.Carts.SetItem(r.Context(), userFrom(r.Context()), item)
	h.respond(w, r, http.StatusOK, updated, err)
}

// removeCartItem godoc
//
//	@Summary	Remove a product from the cart
//	@Tags		cart
//	@Security	BearerAuth
//	@Produce	json
//	@Param		id	path		int	true	"Product ID"
//	@Success	200	{object}	cart.Cart
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	503	{object}	errorResponse
//	@Router		/api/v1/cart/items/{id} [delete]
func (h *Handler) removeCartItem(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	updated, err := h.services.Carts.RemoveItem(r.Context(), userFrom(r.Context()), id)
	h.respond(w, r, http.StatusOK, updated, err)
}

// checkout godoc
//
//	@Summary	Create an order from the cart and empty it
//	@Tags		cart
//	@Security	BearerAuth
//	@Produce	json
//	@Success	201	{object}	order.Order
//	@Failure	401	{object}	errorResponse
//	@Failure	409	{object}	errorResponse	"Cart is empty"
//	@Failure	503	{object}	errorResponse
//	@Router		/api/v1/cart/checkout [post]
func (h *Handler) checkout(w http.ResponseWriter, r *http.Request) {
	created, err := h.services.Carts.Checkout(r.Context(), userFrom(r.Context()))
	h.respond(w, r, http.StatusCreated, created, err)
}
