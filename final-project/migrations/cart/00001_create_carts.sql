-- +goose Up
CREATE TABLE carts (
    user_id      TEXT PRIMARY KEY,
    -- Identifies the current content of the cart; changes with every change.
    checkout_key TEXT NOT NULL DEFAULT gen_random_uuid()::text
);

-- product_id has no foreign key: products live in the catalog database.
CREATE TABLE cart_items (
    user_id    TEXT   NOT NULL REFERENCES carts (user_id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL CHECK (product_id > 0),
    quantity   BIGINT NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (user_id, product_id)
);

-- +goose Down
DROP TABLE cart_items;
DROP TABLE carts;
