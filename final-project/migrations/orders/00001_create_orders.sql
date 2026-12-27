-- +goose Up
CREATE TABLE orders (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    status      TEXT        NOT NULL CHECK (status IN ('new', 'processing', 'completed', 'cancelled')),
    total_price BIGINT      NOT NULL CHECK (total_price > 0),
    created_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE order_items (
    id       BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id BIGINT  NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    name     TEXT    NOT NULL CHECK (name <> ''),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    price    BIGINT  NOT NULL CHECK (price > 0)
);

CREATE TABLE order_status_history (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id   BIGINT      NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    status     TEXT        NOT NULL CHECK (status IN ('new', 'processing', 'completed', 'cancelled')),
    changed_at TIMESTAMPTZ NOT NULL
);

-- PostgreSQL does not index foreign keys by itself.
CREATE INDEX order_items_order_id_idx ON order_items (order_id);
CREATE INDEX order_status_history_order_id_idx ON order_status_history (order_id, id);

-- +goose Down
DROP TABLE order_status_history;
DROP TABLE order_items;
DROP TABLE orders;
