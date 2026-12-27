// Package config reads the settings of the services from the environment.
package config

import (
	"errors"
	"fmt"
	"time"
)

const minSecretLength = 32

// Gateway is the configuration of the public HTTP entry point.
type Gateway struct {
	HTTPAddr    string
	JWTSecret   string
	TokenTTL    time.Duration
	Login       string
	Password    string
	OrdersAddr  string
	CatalogAddr string
	CartAddr    string
}

// Service is the configuration of a gRPC service with its own database.
type Service struct {
	GRPCAddr    string
	DatabaseURL string
}

// Cart is a service that also calls two other services.
type Cart struct {
	Service
	CatalogAddr string
	OrdersAddr  string
}

// reader collects all problems, so they are reported at once.
type reader struct {
	getenv   func(string) string
	problems []error
}

func (r *reader) required(name string) string {
	value := r.getenv(name)
	if value == "" {
		r.problems = append(r.problems, fmt.Errorf("%s is required", name))
	}
	return value
}

func (r *reader) optional(name, fallback string) string {
	if value := r.getenv(name); value != "" {
		return value
	}
	return fallback
}

// LoadGateway reads the gateway settings using getenv (os.Getenv in production).
// Secrets have no defaults: the gateway does not start without them.
func LoadGateway(getenv func(string) string) (Gateway, error) {
	r := &reader{getenv: getenv}
	cfg := Gateway{
		HTTPAddr:    r.optional("HTTP_ADDR", ":8080"),
		JWTSecret:   r.required("JWT_SECRET"),
		TokenTTL:    time.Hour,
		Login:       r.required("AUTH_LOGIN"),
		Password:    r.required("AUTH_PASSWORD"),
		OrdersAddr:  r.required("ORDERS_ADDR"),
		CatalogAddr: r.required("CATALOG_ADDR"),
		CartAddr:    r.required("CART_ADDR"),
	}
	if len(cfg.JWTSecret) < minSecretLength {
		r.problems = append(r.problems, fmt.Errorf("JWT_SECRET must be at least %d characters", minSecretLength))
	}
	if raw := getenv("JWT_TTL"); raw != "" {
		ttl, err := time.ParseDuration(raw)
		if err != nil || ttl <= 0 {
			r.problems = append(r.problems, errors.New("JWT_TTL must be a positive duration such as 30m"))
		}
		cfg.TokenTTL = ttl
	}
	return cfg, errors.Join(r.problems...)
}

func LoadService(getenv func(string) string) (Service, error) {
	r := &reader{getenv: getenv}
	cfg := r.service()
	return cfg, errors.Join(r.problems...)
}

func LoadCart(getenv func(string) string) (Cart, error) {
	r := &reader{getenv: getenv}
	cfg := Cart{Service: r.service(), CatalogAddr: r.required("CATALOG_ADDR"), OrdersAddr: r.required("ORDERS_ADDR")}
	return cfg, errors.Join(r.problems...)
}

func (r *reader) service() Service {
	return Service{GRPCAddr: r.optional("GRPC_ADDR", ":9090"), DatabaseURL: r.required("DATABASE_URL")}
}
