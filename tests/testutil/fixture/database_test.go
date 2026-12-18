//go:build integration

package fixture_test

import (
	"fmt"
	"testing"

	"bearuang/internal/domain"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

func TestDatabaseFixtures(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)

	// Seed prerequisites independently so each constructor is tested in isolation.
	var org domain.Organization
	var principal domain.Principal
	var product domain.Product
	require.NoError(t, db.Get(&org, `INSERT INTO organizations (name, slug) VALUES ('Parent', 'parent') RETURNING *`))
	require.NoError(t, db.Get(&principal, `INSERT INTO principals (kind) VALUES ('user') RETURNING *`))
	require.NoError(t, db.Get(&product, `INSERT INTO products (organization_id, name, description, created_by) VALUES ($1, 'Parent', 'Parent product description', $2) RETURNING *`, org.ID, principal.ID))

	t.Run("principal", func(t *testing.T) {
		// When
		first, second := f.NewPrincipal(t), f.NewPrincipal(t)

		// Then
		require.NotEqual(t, first.ID, second.ID)
		for _, p := range []domain.Principal{first, second} {
			require.True(t, p.IsValid())
			require.True(t, p.IsUser())
			requireStored(t, db, `SELECT * FROM principals WHERE id = $1`, p.ID, p)
		}
	})

	t.Run("organization", func(t *testing.T) {
		// When
		first, second := f.NewOrganization(t), f.NewOrganization(t)

		// Then
		require.NotEqual(t, first.ID, second.ID)
		require.NotEqual(t, first.Slug, second.Slug)
		for _, o := range []domain.Organization{first, second} {
			require.NotEmpty(t, o.Name)
			require.NotEmpty(t, o.Slug)
			require.Nil(t, o.DeletedAt)
			requireStored(t, db, `SELECT * FROM organizations WHERE id = $1`, o.ID, o)
		}
	})

	t.Run("product", func(t *testing.T) {
		// When
		first, second := f.NewProduct(t, org, principal), f.NewProduct(t, org, principal)

		// Then
		require.NotEqual(t, first.ID, second.ID)
		for _, p := range []domain.Product{first, second} {
			require.Equal(t, org.ID, p.OrganizationID)
			require.Equal(t, principal.ID, p.CreatedBy)
			require.NotEmpty(t, p.Name)
			require.Equal(t, domain.CatalogueStatusActive, p.Status)
			require.Nil(t, p.DeletedAt)
			requireStored(t, db, `SELECT * FROM products WHERE id = $1`, p.ID, p)
		}
	})

	t.Run("variant", func(t *testing.T) {
		// When
		first, second := f.NewProductVariant(t, product), f.NewProductVariant(t, product)

		// Then
		require.NotEqual(t, first.ID, second.ID)
		require.NotEqual(t, first.SKU, second.SKU)
		for _, v := range []domain.ProductVariant{first, second} {
			require.Equal(t, product.ID, v.ProductID)
			require.Equal(t, product.OrganizationID, v.OrganizationID)
			require.Equal(t, product.CreatedBy, v.CreatedBy)
			require.NotEmpty(t, v.Name)
			require.NotEmpty(t, v.SKU)
			require.Equal(t, "IDR", v.Currency)
			require.GreaterOrEqual(t, v.Price, int64(0))
			require.GreaterOrEqual(t, v.Stock, 0)
			require.Equal(t, domain.CatalogueStatusActive, v.Status)
			require.Nil(t, v.DeletedAt)
			requireStored(t, db, `SELECT * FROM product_variants WHERE id = $1`, v.ID, v)
		}
	})

	// Given
	closed, err := sqlx.Open(db.DriverName(), "")
	require.NoError(t, err)
	require.NoError(t, closed.Close())
	offline := fixture.NewDatabase(closed)
	const missing = "00000000-0000-0000-0000-000000000000"
	missingProduct := product
	missingProduct.ID = missing

	tests := []struct {
		name   string
		create func(testing.TB)
	}{
		{"principal closed database", func(t testing.TB) { offline.NewPrincipal(t) }},
		{"organization closed database", func(t testing.TB) { offline.NewOrganization(t) }},
		{"product closed database", func(t testing.TB) { offline.NewProduct(t, org, principal) }},
		{"variant closed database", func(t testing.TB) { offline.NewProductVariant(t, product) }},
		{"missing organization", func(t testing.TB) { f.NewProduct(t, domain.Organization{ID: missing}, principal) }},
		{"missing principal", func(t testing.TB) { f.NewProduct(t, org, domain.Principal{ID: missing}) }},
		{"missing product", func(t testing.TB) { f.NewProductVariant(t, missingProduct) }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			before := catalogueRows(t, db)
			reporter := &failureRecorder{TB: t}

			// When
			require.PanicsWithValue(t, reporter, func() { tc.create(reporter) })

			// Then
			require.NotEmpty(t, reporter.message)
			require.Equal(t, before, catalogueRows(t, db))
		})
	}
}

func requireStored[T any](t *testing.T, db *sqlx.DB, query, id string, got T) {
	t.Helper()
	require.NotEmpty(t, id)
	var stored T
	require.NoError(t, db.Get(&stored, query, id))
	require.Equal(t, stored, got)
}

func catalogueRows(t *testing.T, db *sqlx.DB) int {
	t.Helper()
	return testutil.CountRows(t, db, `SELECT (SELECT count(*) FROM products) + (SELECT count(*) FROM product_variants)`)
}

// Capture fatal fixture failures without terminating the surrounding subtest.
type failureRecorder struct {
	testing.TB
	message string
}

func (r *failureRecorder) Errorf(format string, args ...any) {
	r.message = fmt.Sprintf(format, args...)
}
func (r *failureRecorder) FailNow()                          { panic(r) }
func (r *failureRecorder) Fatal(args ...any)                 { r.message = fmt.Sprint(args...); r.FailNow() }
func (r *failureRecorder) Fatalf(format string, args ...any) { r.Errorf(format, args...); r.FailNow() }
