.PHONY: up down build test test-integration cover fmt vet check proto swagger

TEST_DB := order-service-test-db
TEST_URL := postgres://postgres:test@localhost:55432

up:
	docker compose up -d --build

down:
	docker compose down

build:
	go build ./...

test:
	go test ./...

# Starts a disposable PostgreSQL, runs all tests against it and removes it.
test-integration:
	docker rm -f $(TEST_DB) >/dev/null 2>&1 || true
	docker run -d --name $(TEST_DB) -e POSTGRES_PASSWORD=test -e POSTGRES_DB=orders_test -p 127.0.0.1:55432:5432 postgres:17-alpine
	until docker exec $(TEST_DB) pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; do sleep 1; done
	docker exec $(TEST_DB) createdb -U postgres catalog_test
	docker exec $(TEST_DB) createdb -U postgres cart_test
	TEST_ORDERS_DATABASE_URL='$(TEST_URL)/orders_test?sslmode=disable' \
	TEST_CATALOG_DATABASE_URL='$(TEST_URL)/catalog_test?sslmode=disable' \
	TEST_CART_DATABASE_URL='$(TEST_URL)/cart_test?sslmode=disable' \
	go test -race -count=1 ./...; \
	status=$$?; docker rm -f $(TEST_DB) >/dev/null; exit $$status

cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out

fmt:
	gofmt -w .

vet:
	go vet ./...

check: fmt vet test build

# Needs protoc, protoc-gen-go and protoc-gen-go-grpc.
proto:
	protoc -I proto --go_out=. --go_opt=module=example.com/order-service \
		--go-grpc_out=. --go-grpc_opt=module=example.com/order-service \
		order/v1/order.proto catalog/v1/catalog.proto cart/v1/cart.proto

# Needs swag v1.16.4.
swagger:
	swag init -g cmd/gateway/main.go -o docs --parseInternal
