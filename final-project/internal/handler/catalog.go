package handler

import (
	"net/http"

	"example.com/order-service/internal/catalog"
)

// createProduct godoc
//
//	@Summary	Add a product to the catalog
//	@Tags		catalog
//	@Security	BearerAuth
//	@Accept		json
//	@Produce	json
//	@Param		product	body		catalog.CreateProductInput	true	"Name and price in minimal units"
//	@Success	201		{object}	catalog.Product
//	@Failure	400		{object}	errorResponse	"Invalid JSON or product"
//	@Failure	401		{object}	errorResponse
//	@Failure	500		{object}	errorResponse
//	@Failure	503		{object}	errorResponse
//	@Router		/api/v1/products [post]
func (h *Handler) createProduct(w http.ResponseWriter, r *http.Request) {
	var input catalog.CreateProductInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, errInvalidJSON)
		return
	}
	created, err := h.services.Catalog.Create(r.Context(), input)
	h.respond(w, r, http.StatusCreated, created, err)
}

// listProducts godoc
//
//	@Summary	List products
//	@Tags		catalog
//	@Security	BearerAuth
//	@Produce	json
//	@Success	200	{array}		catalog.Product
//	@Failure	401	{object}	errorResponse
//	@Failure	503	{object}	errorResponse
//	@Router		/api/v1/products [get]
func (h *Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	products, err := h.services.Catalog.List(r.Context(), nil)
	h.respond(w, r, http.StatusOK, products, err)
}

// getProduct godoc
//
//	@Summary	Get a product by ID
//	@Tags		catalog
//	@Security	BearerAuth
//	@Produce	json
//	@Param		id	path		int	true	"Product ID"
//	@Success	200	{object}	catalog.Product
//	@Failure	400	{object}	errorResponse
//	@Failure	401	{object}	errorResponse
//	@Failure	404	{object}	errorResponse
//	@Failure	503	{object}	errorResponse
//	@Router		/api/v1/products/{id} [get]
func (h *Handler) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	found, err := h.services.Catalog.GetByID(r.Context(), id)
	h.respond(w, r, http.StatusOK, found, err)
}
