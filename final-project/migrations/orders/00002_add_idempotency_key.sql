-- +goose Up
-- A repeated checkout sends the same key and must not create a second order.
ALTER TABLE orders ADD COLUMN idempotency_key TEXT UNIQUE;

-- +goose Down
ALTER TABLE orders DROP COLUMN idempotency_key;
