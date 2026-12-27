package grpcapi

import (
	"context"

	"example.com/order-service/internal/catalog"
	catalogv1 "example.com/order-service/internal/gen/catalog/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Catalog is implemented by the catalog service and by its client.
type Catalog interface {
	Create(ctx context.Context, input catalog.CreateProductInput) (catalog.Product, error)
	GetByID(ctx context.Context, id int64) (catalog.Product, error)
	List(ctx context.Context, ids []int64) ([]catalog.Product, error)
}

func productToProto(value catalog.Product) *catalogv1.Product {
	return &catalogv1.Product{Id: value.ID, Name: value.Name, Price: value.Price, CreatedAt: timestamppb.New(value.CreatedAt)}
}

func productFromProto(value *catalogv1.Product) catalog.Product {
	return catalog.Product{ID: value.GetId(), Name: value.GetName(), Price: value.GetPrice(), CreatedAt: value.GetCreatedAt().AsTime()}
}

type catalogServer struct {
	catalogv1.UnimplementedCatalogServiceServer
	catalog Catalog
}

func RegisterCatalog(server grpc.ServiceRegistrar, products Catalog) {
	catalogv1.RegisterCatalogServiceServer(server, &catalogServer{catalog: products})
}

func (s *catalogServer) CreateProduct(ctx context.Context, request *catalogv1.CreateProductRequest) (*catalogv1.Product, error) {
	created, err := s.catalog.Create(ctx, catalog.CreateProductInput{Name: request.GetName(), Price: request.GetPrice()})
	if err != nil {
		return nil, err
	}
	return productToProto(created), nil
}

func (s *catalogServer) GetProduct(ctx context.Context, request *catalogv1.GetProductRequest) (*catalogv1.Product, error) {
	found, err := s.catalog.GetByID(ctx, request.GetId())
	if err != nil {
		return nil, err
	}
	return productToProto(found), nil
}

func (s *catalogServer) ListProducts(ctx context.Context, request *catalogv1.ListProductsRequest) (*catalogv1.ListProductsResponse, error) {
	products, err := s.catalog.List(ctx, request.GetIds())
	if err != nil {
		return nil, err
	}
	response := &catalogv1.ListProductsResponse{Products: make([]*catalogv1.Product, len(products))}
	for i, value := range products {
		response.Products[i] = productToProto(value)
	}
	return response, nil
}

// CatalogClient calls the catalog service over gRPC.
type CatalogClient struct {
	client catalogv1.CatalogServiceClient
}

func NewCatalogClient(conn grpc.ClientConnInterface) *CatalogClient {
	return &CatalogClient{client: catalogv1.NewCatalogServiceClient(conn)}
}

func (c *CatalogClient) Create(ctx context.Context, input catalog.CreateProductInput) (catalog.Product, error) {
	reply, err := c.client.CreateProduct(ctx, &catalogv1.CreateProductRequest{Name: input.Name, Price: input.Price})
	if err != nil {
		return catalog.Product{}, err
	}
	return productFromProto(reply), nil
}

func (c *CatalogClient) GetByID(ctx context.Context, id int64) (catalog.Product, error) {
	reply, err := c.client.GetProduct(ctx, &catalogv1.GetProductRequest{Id: id})
	if err != nil {
		return catalog.Product{}, err
	}
	return productFromProto(reply), nil
}

func (c *CatalogClient) List(ctx context.Context, ids []int64) ([]catalog.Product, error) {
	reply, err := c.client.ListProducts(ctx, &catalogv1.ListProductsRequest{Ids: ids})
	if err != nil {
		return nil, err
	}
	products := make([]catalog.Product, len(reply.GetProducts()))
	for i, value := range reply.GetProducts() {
		products[i] = productFromProto(value)
	}
	return products, nil
}
