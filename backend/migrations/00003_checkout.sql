CREATE TABLE carts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid UNIQUE REFERENCES users (id),
    guest_hash bytea UNIQUE,
    expires_at timestamptz,
    CHECK ((user_id IS NOT NULL AND guest_hash IS NULL AND expires_at IS NULL)
        OR (user_id IS NULL AND guest_hash IS NOT NULL AND expires_at IS NOT NULL))
);

CREATE TABLE cart_items (
    cart_id uuid NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    product_id uuid NOT NULL,
    quantity bigint NOT NULL CHECK (quantity > 0),
    title text NOT NULL,
    title_en text,
    unit_price bigint NOT NULL CHECK (unit_price >= 0),
    PRIMARY KEY (cart_id, product_id)
);

CREATE INDEX cart_items_by_product ON cart_items (product_id);

CREATE FUNCTION keep_cart_item_snapshot() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE cart_items
    SET title = OLD.title, title_en = OLD.title_en, unit_price = OLD.price
    WHERE product_id = OLD.id;
    RETURN OLD;
END;
$$;

CREATE TRIGGER keep_cart_item_snapshot BEFORE DELETE ON products
    FOR EACH ROW EXECUTE FUNCTION keep_cart_item_snapshot();

CREATE TABLE receipts (
    id uuid PRIMARY KEY,
    cart_id uuid NOT NULL REFERENCES carts (id),
    idempotency_key uuid NOT NULL,
    request_hash bytea NOT NULL,
    snapshot_ru jsonb NOT NULL,
    snapshot_en jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    UNIQUE (cart_id, idempotency_key)
);
