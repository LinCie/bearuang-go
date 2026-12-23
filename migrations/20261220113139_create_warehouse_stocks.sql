-- +goose Up
-- Development only: legacy quantities have no warehouse allocation. This reset is irreversible.
UPDATE product_variants SET stock = 0 WHERE stock <> 0;

CREATE TABLE warehouse_stocks (
    organization_id uuid NOT NULL REFERENCES organizations (id),
    warehouse_id uuid NOT NULL,
    variant_id uuid NOT NULL,
    quantity integer NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (organization_id, warehouse_id, variant_id),
    FOREIGN KEY (organization_id, warehouse_id) REFERENCES warehouses (organization_id, id),
    FOREIGN KEY (organization_id, variant_id) REFERENCES product_variants (organization_id, id)
);

CREATE INDEX warehouse_stocks_variant_idx ON warehouse_stocks (organization_id, variant_id);

-- +goose Down
DROP TABLE warehouse_stocks;
