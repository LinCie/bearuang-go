package fixture

import (
	"testing"

	"bearuang/internal/domain"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

type Database struct {
	db *sqlx.DB
}

func NewDatabase(db *sqlx.DB) Database {
	return Database{db: db}
}

func (f Database) NewPrincipal(t testing.TB) domain.Principal {
	t.Helper()
	var principal domain.Principal
	require.NoError(t, f.db.Get(&principal, `INSERT INTO principals (kind) VALUES ('user') RETURNING *`))
	return principal
}

func (f Database) NewOrganization(t testing.TB) domain.Organization {
	t.Helper()
	var org domain.Organization
	require.NoError(t, f.db.Get(&org, `
		INSERT INTO organizations (name, slug)
		VALUES ('Coffee Shop', 'coffee-shop-' || uuidv7()) RETURNING *`))
	return org
}

func (f Database) NewProduct(t testing.TB, org domain.Organization, principal domain.Principal) domain.Product {
	t.Helper()
	var product domain.Product
	require.NoError(t, f.db.Get(&product, `
		INSERT INTO products (organization_id, name, description, created_by)
		VALUES ($1, 'Coffee', 'Coffee product description', $2) RETURNING *`, org.ID, principal.ID))
	return product
}

func (f Database) NewProductVariant(t testing.TB, product domain.Product) domain.ProductVariant {
	t.Helper()
	var variant domain.ProductVariant
	require.NoError(t, f.db.Get(&variant, `
		INSERT INTO product_variants (organization_id, product_id, name, price, stock, sku, created_by)
		VALUES ($1, $2, 'Large', 15000, 10, 'coffee-' || uuidv7(), $3) RETURNING *`,
		product.OrganizationID, product.ID, product.CreatedBy))
	return variant
}
