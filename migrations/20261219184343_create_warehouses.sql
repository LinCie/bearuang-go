-- +goose Up
CREATE TABLE warehouses (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,

    UNIQUE (organization_id, id)
);

CREATE INDEX warehouses_organization_id_idx ON warehouses (organization_id);

-- +goose Down
DROP TABLE warehouses;
