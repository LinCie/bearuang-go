-- +goose Up
ALTER TABLE products
    ADD COLUMN category_id uuid,
    ADD FOREIGN KEY (organization_id, category_id)
        REFERENCES categories (organization_id, id);

CREATE INDEX products_organization_category_idx
    ON products (organization_id, category_id);

-- +goose Down
ALTER TABLE products DROP COLUMN category_id;
