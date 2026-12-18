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

func (f Database) NewCategory(t testing.TB, org domain.Organization, name string, parentID *string) domain.Category {
	t.Helper()
	var category domain.Category
	require.NoError(t, f.db.Get(&category, `
		INSERT INTO categories (organization_id, name, parent_id)
		VALUES ($1, $2, $3) RETURNING *`, org.ID, name, parentID))
	return category
}

func (f Database) NewProduct(t testing.TB, org domain.Organization, principal domain.Principal) domain.Product {
	t.Helper()
	var product domain.Product
	require.NoError(t, f.db.Get(&product, `
		INSERT INTO products (organization_id, name, description, created_by)
		VALUES ($1, 'Coffee', 'Coffee product description', $2) RETURNING *`, org.ID, principal.ID))
	return product
}

func (f Database) AssignProductCategory(t testing.TB, product domain.Product, category domain.Category) {
	t.Helper()
	_, err := f.db.Exec(`UPDATE products SET category_id = $1 WHERE id = $2`, category.ID, product.ID)
	require.NoError(t, err)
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
