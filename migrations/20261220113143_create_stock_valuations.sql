-- +goose Up
CREATE TABLE stock_valuations (
    organization_id uuid NOT NULL,
    variant_id uuid NOT NULL,
    inventory_value numeric(38,6) NOT NULL CHECK (inventory_value >= 0),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (organization_id, variant_id),
    FOREIGN KEY (organization_id, variant_id) REFERENCES product_variants (organization_id, id)
);

ALTER TABLE stock_movements
    ADD COLUMN unit_cost numeric(38,6) CHECK (unit_cost >= 0),
    ADD COLUMN value_change numeric(38,6),
    ADD COLUMN quantity_after integer CHECK (quantity_after >= 0),
    ADD COLUMN inventory_value_after numeric(38,6) CHECK (inventory_value_after >= 0);

-- +goose Down
ALTER TABLE stock_movements
    DROP COLUMN inventory_value_after,
    DROP COLUMN quantity_after,
    DROP COLUMN value_change,
    DROP COLUMN unit_cost;
DROP TABLE stock_valuations;
