-- +goose Up
ALTER TABLE product_variants ADD CONSTRAINT product_variants_organization_id_id_key UNIQUE (organization_id, id);

-- +goose Down
ALTER TABLE product_variants DROP CONSTRAINT product_variants_organization_id_id_key;
