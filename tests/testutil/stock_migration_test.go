//go:build integration

package testutil

import (
	"testing"

	"bearuang/tests/testutil/fixture"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestStockMigration(t *testing.T) {
	db := NewTestDB(t)
	dir := migrationsDir(t)
	require.NoError(t, goose.DownTo(db.DB, dir, 20261219184343))
	f := fixture.NewDatabase(db)
	p := f.NewProduct(t, f.NewOrganization(t), f.NewPrincipal(t))
	v := f.NewProductVariant(t, p)
	_, err := db.Exec(`UPDATE product_variants SET stock=10 WHERE id=$1`, v.ID)
	require.NoError(t, err)
	require.NoError(t, goose.Up(db.DB, dir))
	require.Equal(t, 1, CountRows(t, db, `SELECT count(*) FROM product_variants v JOIN products p ON p.id=v.product_id WHERE p.id=$1 AND v.id=$2 AND v.sku=$3 AND v.stock=0`, p.ID, v.ID, v.SKU))
	require.Zero(t, CountRows(t, db, `SELECT count(*) FROM stock_movements`))
	require.Zero(t, CountRows(t, db, `SELECT count(*) FROM warehouse_stocks`))
}
