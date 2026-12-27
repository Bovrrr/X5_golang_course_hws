-- +goose Up
CREATE TABLE products (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT        NOT NULL CHECK (name <> ''),
    price      BIGINT      NOT NULL CHECK (price > 0),
    created_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE products;
