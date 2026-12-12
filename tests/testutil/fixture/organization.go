package fixture

import (
	"fmt"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func SeedOrganization(t *testing.T, db *sqlx.DB, suffix string) string {
	t.Helper()

	var id string
	err := db.QueryRowx(
		`INSERT INTO organizations (name, slug) VALUES ($1, $2) RETURNING id`,
		fmt.Sprintf("Org %s", suffix),
		fmt.Sprintf("org-%s", suffix),
	).Scan(&id)
	require.NoError(t, err)
	return id
}
