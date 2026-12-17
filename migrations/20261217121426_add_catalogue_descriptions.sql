-- +goose Up
ALTER TABLE products
    ADD COLUMN description text NOT NULL DEFAULT '';
ALTER TABLE products
    ALTER COLUMN description DROP DEFAULT;

ALTER TABLE product_variants
    ADD COLUMN description text;

-- +goose Down
ALTER TABLE product_variants DROP COLUMN description;
ALTER TABLE products DROP COLUMN description;
