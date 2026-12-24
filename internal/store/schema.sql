-- CHECK (stock >= 0) is left out on purpose, so the oversell bug stays visible.
CREATE TABLE IF NOT EXISTS products (
    id    BIGINT PRIMARY KEY,
    name  TEXT   NOT NULL,
    stock INT    NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id BIGINT      NOT NULL REFERENCES products (id),
    user_id    BIGINT      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
