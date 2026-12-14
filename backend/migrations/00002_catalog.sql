CREATE TABLE categories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title text NOT NULL CHECK (btrim(title) <> ''),
    description text NOT NULL,
    title_en text,
    description_en text
);

CREATE TABLE products (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id uuid NOT NULL REFERENCES categories (id),
    title text NOT NULL CHECK (btrim(title) <> ''),
    description text NOT NULL,
    title_en text,
    description_en text,
    price bigint NOT NULL CHECK (price >= 0)
);

CREATE INDEX products_category_id_idx ON products (category_id, id);

CREATE TABLE pickup_locations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title text NOT NULL CHECK (btrim(title) <> ''),
    address text NOT NULL CHECK (btrim(address) <> ''),
    title_en text,
    address_en text
);

CREATE TABLE images (
    id uuid PRIMARY KEY,
    storage_key text NOT NULL UNIQUE
);

CREATE TABLE product_images (
    product_id uuid NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    image_id uuid NOT NULL REFERENCES images (id),
    position integer NOT NULL CHECK (position >= 0),
    PRIMARY KEY (product_id, image_id),
    UNIQUE (product_id, position)
);

CREATE INDEX product_images_image_id_idx ON product_images (image_id);
