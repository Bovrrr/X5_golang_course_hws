package service

import (
	"context"
	"math"

	"example.com/order-service/internal/cart"
	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/order"
)

// ProductCatalog is what the cart needs from the catalog service.
type ProductCatalog interface {
	GetByID(ctx context.Context, id int64) (catalog.Product, error)
	List(ctx context.Context, ids []int64) ([]catalog.Product, error)
}

// OrderCreator is what the cart needs from the order service.
type OrderCreator interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
}

type CartService struct {
	repository cart.Repository
	catalog    ProductCatalog
	orders     OrderCreator
}

func NewCartService(repository cart.Repository, products ProductCatalog, orders OrderCreator) *CartService {
	return &CartService{repository: repository, catalog: products, orders: orders}
}

func (s *CartService) Get(ctx context.Context, userID string) (cart.Cart, error) {
	items, err := s.repository.Items(ctx, userID)
	if err != nil {
		return cart.Cart{}, err
	}
	lines, err := s.lines(ctx, items)
	if err != nil {
		return cart.Cart{}, err
	}

	result := cart.Cart{Items: lines}
	for _, line := range lines {
		if line.Price > (math.MaxInt64-result.TotalPrice)/line.Quantity {
			return cart.Cart{}, cart.ErrInvalidItem
		}
		result.TotalPrice += line.Price * line.Quantity
	}
	return result, nil
}

func (s *CartService) SetItem(ctx context.Context, userID string, item cart.Item) (cart.Cart, error) {
	if item.Quantity <= 0 || item.Quantity > math.MaxInt32 {
		return cart.Cart{}, cart.ErrInvalidItem
	}
	if _, err := s.catalog.GetByID(ctx, item.ProductID); err != nil {
		return cart.Cart{}, err
	}
	if err := s.repository.SetItem(ctx, userID, item); err != nil {
		return cart.Cart{}, err
	}
	return s.Get(ctx, userID)
}

func (s *CartService) RemoveItem(ctx context.Context, userID string, productID int64) (cart.Cart, error) {
	if err := s.repository.RemoveItem(ctx, userID, productID); err != nil {
		return cart.Cart{}, err
	}
	return s.Get(ctx, userID)
}

// Checkout creates an order with the current prices and empties the cart.
func (s *CartService) Checkout(ctx context.Context, userID string) (order.Order, error) {
	var created order.Order
	err := s.repository.Checkout(ctx, userID, func(key string, items []cart.Item) error {
		if len(items) == 0 {
			return cart.ErrEmptyCart
		}
		lines, err := s.lines(ctx, items)
		if err != nil {
			return err
		}
		input := order.CreateOrderInput{IdempotencyKey: key}
		for _, line := range lines {
			input.Items = append(input.Items, order.Item{Name: line.Name, Quantity: int(line.Quantity), Price: line.Price})
		}
		created, err = s.orders.Create(ctx, input)
		return err
	})
	if err != nil {
		return order.Order{}, err
	}
	return created, nil
}

// lines adds names and prices to the items with one call to the catalog.
func (s *CartService) lines(ctx context.Context, items []cart.Item) ([]cart.Line, error) {
	lines := make([]cart.Line, 0, len(items))
	if len(items) == 0 {
		return lines, nil // List without IDs would return the whole catalog
	}
	ids := make([]int64, len(items))
	for i, item := range items {
		ids[i] = item.ProductID
	}
	products, err := s.catalog.List(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]catalog.Product, len(products))
	for _, p := range products {
		byID[p.ID] = p
	}
	for _, item := range items {
		product, ok := byID[item.ProductID]
		if !ok {
			return nil, catalog.ErrProductNotFound
		}
		lines = append(lines, cart.Line{ProductID: product.ID, Name: product.Name, Price: product.Price, Quantity: item.Quantity})
	}
	return lines, nil
}
