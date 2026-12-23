-- +goose Up
CREATE TABLE stock_movements (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    warehouse_id uuid NOT NULL,
    variant_id uuid NOT NULL,
    type text NOT NULL CHECK (type IN ('purchase', 'sale', 'adjustment_increase', 'adjustment_decrease')),
    quantity integer NOT NULL CHECK (quantity > 0),
    reason text,
    created_by uuid NOT NULL REFERENCES principals (id),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (type NOT IN ('adjustment_increase', 'adjustment_decrease') OR (reason IS NOT NULL AND reason ~ '[^[:space:]]')),
    FOREIGN KEY (organization_id, warehouse_id) REFERENCES warehouses (organization_id, id),
    FOREIGN KEY (organization_id, variant_id) REFERENCES product_variants (organization_id, id)
);

CREATE INDEX stock_movements_organization_idx ON stock_movements (organization_id, created_at DESC, id DESC);
CREATE INDEX stock_movements_warehouse_idx ON stock_movements (organization_id, warehouse_id, created_at DESC, id DESC);
CREATE INDEX stock_movements_variant_idx ON stock_movements (organization_id, variant_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE stock_movements;
