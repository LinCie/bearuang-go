-- +goose Up
CREATE TABLE categories (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    organization_id uuid NOT NULL REFERENCES organizations (id),
    name text NOT NULL,
    parent_id uuid,

    UNIQUE (organization_id, id),

    FOREIGN KEY (organization_id, parent_id)
        REFERENCES categories (organization_id, id),

    CHECK (parent_id IS DISTINCT FROM id),
    CHECK (btrim(name) <> '')
);

CREATE INDEX categories_organization_parent_idx
    ON categories (organization_id, parent_id);

-- +goose Down
DROP TABLE categories;
