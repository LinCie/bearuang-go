-- +goose Up
CREATE TABLE audit_logs (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    actor_id uuid NOT NULL REFERENCES principals (id),
    module text NOT NULL,
    action text NOT NULL,
    entity_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX audit_logs_actor_id_idx ON audit_logs (actor_id);
CREATE INDEX audit_logs_module_created_at_idx ON audit_logs (module, created_at);
CREATE INDEX audit_logs_module_entity_id_idx ON audit_logs (module, entity_id);

-- +goose Down
DROP TABLE audit_logs;
