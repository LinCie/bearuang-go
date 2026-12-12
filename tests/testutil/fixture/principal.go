package fixture

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func SeedPrincipal(t *testing.T, db *sqlx.DB) string {
	t.Helper()

	var id string
	err := db.QueryRowx(`INSERT INTO principals (kind) VALUES ('user') RETURNING id`).Scan(&id)
	require.NoError(t, err)
	return id
}
