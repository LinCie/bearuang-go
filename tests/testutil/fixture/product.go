package fixture

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func SeedProduct(t *testing.T, db *sqlx.DB, orgID, principalID, name string, softDeleted bool) string {
	t.Helper()

	var deletedAt any
	if softDeleted {
		deletedAt = time.Now().UTC()
	}

	var id string
	err := db.QueryRowx(
		`INSERT INTO products (organization_id, name, status, created_by, deleted_at)
		VALUES ($1, $2, 'active', $3, $4)
		RETURNING id`,
		orgID,
		name,
		principalID,
		deletedAt,
	).Scan(&id)
	require.NoError(t, err)
	return id
}
