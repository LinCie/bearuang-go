-- +goose Up
CREATE TABLE principals (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    kind text NOT NULL
);

-- +goose Down
DROP TABLE principals;
