-- +goose Up
CREATE TABLE organizations (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    name text NOT NULL,
    slug text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE UNIQUE INDEX organizations_slug_active_idx ON organizations (slug) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE organizations;
