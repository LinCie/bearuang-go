//go:build integration

package variant_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/variant"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/database"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestRepository_Create(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("inserts variant for active product", func(t *testing.T) {
		// Given
		description := "Large roast variant"
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)

		// When
		created, err := repo.Create(ctx, domain.ProductVariant{
			OrganizationID: org.ID, ProductID: product.ID, CreatedBy: principal.ID,
			Name: "Large", Description: &description, Price: 15000, Currency: "IDR", Stock: 10, SKU: "coffee-large", Status: domain.CatalogueStatusActive,
		})

		// Then
		require.NoError(t, err)
		require.NotEmpty(t, created.ID)
		require.Equal(t, org.ID, created.OrganizationID)
		require.Equal(t, product.ID, created.ProductID)
		require.Equal(t, "Large", created.Name)
		require.Equal(t, &description, created.Description)
		require.Equal(t, int64(15000), created.Price)
		require.Equal(t, "IDR", created.Currency)
		require.Equal(t, 10, created.Stock)
		require.Equal(t, "coffee-large", created.SKU)
		require.Equal(t, domain.CatalogueStatusActive, created.Status)
		require.Equal(t, principal.ID, created.CreatedBy)
		require.False(t, created.CreatedAt.IsZero())
		require.False(t, created.UpdatedAt.IsZero())
		require.Nil(t, created.DeletedAt)
	})

	t.Run("stores a null description when omitted", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)

		// When
		created, err := repo.Create(ctx, domain.ProductVariant{
			OrganizationID: org.ID, ProductID: product.ID, CreatedBy: principal.ID,
			Name: "Regular", Price: 1000, Currency: "IDR", Stock: 2, SKU: "coffee-regular", Status: domain.CatalogueStatusActive,
		})

		// Then
		require.NoError(t, err)
		require.Nil(t, created.Description)
	})

	t.Run("returns product not found when parent product is missing, cross-org, or soft-deleted", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		otherProduct := f.NewProduct(t, otherOrg, principal)
		deletedProduct := f.NewProduct(t, org, principal)
		_, err := db.Exec(`UPDATE products SET deleted_at = now() WHERE id = $1`, deletedProduct.ID)
		require.NoError(t, err)

		tests := []struct {
			name      string
			productID string
		}{
			{name: "missing product", productID: "00000000-0000-0000-0000-000000000099"},
			{name: "cross-organization product", productID: otherProduct.ID},
			{name: "soft-deleted product", productID: deletedProduct.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Create(ctx, domain.ProductVariant{
					OrganizationID: org.ID,
					ProductID:      tc.productID,
					Name:           "Orphan",
					Price:          1000,
					Currency:       "IDR",
					Stock:          1,
					SKU:            "orphan-" + tc.name,
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principal.ID,
				})

				// Then
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("enforces SKU uniqueness per organization including soft-deleted rows", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		productA := f.NewProduct(t, org, principal)
		productB := f.NewProduct(t, org, principal)
		otherOrgProduct := f.NewProduct(t, otherOrg, principal)

		first := f.NewProductVariant(t, productA)

		// Same product, same org -> SKU conflict.
		duplicate := first
		duplicate.ID = ""
		duplicate.Name = "Duplicate"

		// When
		_, err := repo.Create(ctx, duplicate)

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)

		// Different product, same org -> SKU conflict.
		duplicate.ProductID = productB.ID

		// When
		_, err = repo.Create(ctx, duplicate)

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)

		// Soft-deleted variant still reserves (organization_id, sku).
		require.NoError(t, repo.SoftDelete(ctx, org.ID, productA.ID, first.ID))
		duplicate.ProductID = productA.ID

		// When
		_, err = repo.Create(ctx, duplicate)

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)

		// Different organization can reuse the same SKU.
		duplicate.OrganizationID = otherOrg.ID
		duplicate.ProductID = otherOrgProduct.ID

		// When
		otherOrgVariant, err := repo.Create(ctx, duplicate)

		// Then
		require.NoError(t, err)
		require.Equal(t, first.SKU, otherOrgVariant.SKU)
	})

	t.Run("sees uncommitted parent product and rolls back inside transaction", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		rollbackErr := errors.New("rollback")

		// When
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			executor := database.ExecutorFor(txCtx, db)
			var txProductID string
			err := executor.QueryRowxContext(
				txCtx,
				`INSERT INTO products (organization_id, name, description, status, created_by) VALUES ($1, 'Tx Product', 'Transactional product', 'active', $2) RETURNING id`,
				org.ID,
				principal.ID,
			).Scan(&txProductID)
			require.NoError(t, err)

			created, err := repo.Create(txCtx, domain.ProductVariant{
				OrganizationID: org.ID,
				ProductID:      txProductID,
				Name:           "Tx Variant",
				Price:          2000,
				Currency:       "IDR",
				Stock:          3,
				SKU:            "tx-variant",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      principal.ID,
			})
			require.NoError(t, err)
			require.Equal(t, txProductID, created.ProductID)
			return rollbackErr
		})

		// Then
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE organization_id = $1`, org.ID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		tests := []struct {
			name    string
			ctx     context.Context
			variant domain.ProductVariant
		}{
			{
				name: "negative price check constraint",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Neg Price",
					Price:          -1,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "neg-price",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principal.ID,
				},
			},
			{
				name: "negative stock check constraint",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Neg Stock",
					Price:          0,
					Currency:       "IDR",
					Stock:          -1,
					SKU:            "neg-stock",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principal.ID,
				},
			},
			{
				name: "invalid status check constraint",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Bad Status",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "bad-status",
					Status:         domain.CatalogueStatus("archived"),
					CreatedBy:      principal.ID,
				},
			},
			{
				name: "missing principal foreign key",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Missing Principal",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "missing-principal",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      "00000000-0000-0000-0000-000000000099",
				},
			},
			{
				name: "invalid product uuid",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: org.ID,
					ProductID:      "not-a-uuid",
					Name:           "Bad UUID",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "bad-uuid",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principal.ID,
				},
			},
			{
				name: "cancelled context",
				ctx:  cancelledCtx,
				variant: domain.ProductVariant{
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Cancelled",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "cancelled",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principal.ID,
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Create(tc.ctx, tc.variant)

				// Then
				require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
			})
		}
	})
}

func TestRepository_ListByProductPaginated(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	ctx := context.Background()
	org := f.NewOrganization(t)
	other := f.NewOrganization(t)
	principal := f.NewPrincipal(t)
	product := f.NewProduct(t, org, principal)
	f.NewProductVariant(t, f.NewProduct(t, org, principal))
	f.NewProductVariant(t, f.NewProduct(t, other, principal))
	deleted := f.NewProductVariant(t, product)
	require.NoError(t, repo.SoftDelete(ctx, org.ID, product.ID, deleted.ID))

	ids := make([]string, 101)
	for i := range ids {
		ids[i] = f.NewProductVariant(t, product).ID
	}
	slices.Sort(ids)
	_, err := db.Exec(`UPDATE product_variants SET created_at = CASE WHEN id = $1 THEN now() ELSE now() - interval '1 day' END WHERE product_id = $2`, ids[0], product.ID)
	require.NoError(t, err)
	ids = append(ids[1:], ids[0])

	paginationTests := []struct {
		name          string
		limit, offset int
		want          []string
	}{
		{"first", 2, 0, ids[:2]}, {"next", 2, 2, ids[2:4]},
		{"single", 1, 1, ids[1:2]}, {"maximum", 100, 0, ids[:100]},
		{"partial", 2, 100, ids[100:]}, {"end", 2, 101, []string{}}, {"past end", 2, 102, []string{}},
	}

	for _, tc := range paginationTests {
		t.Run(tc.name, func(t *testing.T) {
			// When
			got, err := repo.ListByProductPaginated(ctx, org.ID, product.ID, pagination.Params{Limit: tc.limit, Offset: tc.offset})

			// Then
			require.NoError(t, err)
			require.Equal(t, int64(101), got.Total)
			require.NotNil(t, got.Data)
			actual := make([]string, len(got.Data))
			for i, v := range got.Data {
				actual[i] = v.ID
			}
			require.Equal(t, tc.want, actual)
		})
	}

	emptyTests := []struct{ name, orgID, productID string }{
		{"wrong organization", other.ID, product.ID},
		{"empty product", org.ID, f.NewProduct(t, org, principal).ID},
	}

	for _, tc := range emptyTests {
		t.Run(tc.name, func(t *testing.T) {
			// When
			got, err := repo.ListByProductPaginated(ctx, tc.orgID, tc.productID, pagination.Params{Limit: 20})

			// Then
			require.NoError(t, err)
			require.Equal(t, pagination.Result[domain.ProductVariant]{Data: []domain.ProductVariant{}}, got)
		})
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	failureTests := []struct {
		name      string
		ctx       context.Context
		productID string
		offset    int
	}{
		{"count failure", ctx, "not-a-uuid", 0},
		{"cancelled context", cancelled, product.ID, 0},
		// PostgreSQL rejects a negative OFFSET on the data query only.
		{"select failure", ctx, product.ID, -1},
	}

	for _, tc := range failureTests {
		t.Run(tc.name, func(t *testing.T) {
			// When
			_, err := repo.ListByProductPaginated(tc.ctx, org.ID, tc.productID, pagination.Params{Limit: 1, Offset: tc.offset})

			// Then
			require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
		})
	}
}

func TestRepository_ListByProductSearch(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	ctx := context.Background()
	org := f.NewOrganization(t)
	principal := f.NewPrincipal(t)
	product := f.NewProduct(t, org, principal)

	byName := f.NewProductVariant(t, product)
	bySKU := f.NewProductVariant(t, product)
	byDescription := f.NewProductVariant(t, product)

	variantsToSeed := []struct {
		variant     domain.ProductVariant
		name        string
		sku         string
		description string
	}{
		{byName, "Vanilla Latte", "sku-name", "sweet roast"},
		{bySKU, "Special Roast", "LATTE-200", "dark roast"},
		{byDescription, "Seasonal Drink", "sku-description", "Cacao nibs"},
	}

	for _, tc := range variantsToSeed {
		_, err := db.Exec(`UPDATE product_variants SET name = $2, sku = $3, description = $4 WHERE id = $1`, tc.variant.ID, tc.name, tc.sku, tc.description)
		require.NoError(t, err)
	}

	tests := []struct {
		name      string
		search    string
		wantID    string
		wantTotal int64
	}{
		{name: "case insensitive partial name match", search: "vanilla", wantID: byName.ID, wantTotal: 1},
		{name: "SKU match", search: "latte-2", wantID: bySKU.ID, wantTotal: 1},
		{name: "description match", search: "cacao", wantID: byDescription.ID, wantTotal: 1},
		{name: "no matches", search: "not-found", wantTotal: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// When
			got, err := repo.ListByProductPaginated(ctx, org.ID, product.ID, pagination.Params{Limit: 20, Search: tc.search})

			// Then
			require.NoError(t, err)
			require.Equal(t, tc.wantTotal, got.Total)
			if tc.wantID == "" {
				require.Empty(t, got.Data)
				return
			}
			require.Len(t, got.Data, 1)
			require.Equal(t, tc.wantID, got.Data[0].ID)
		})
	}
}

func TestRepository_ListByProduct(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	ctx := context.Background()

	t.Run("returns empty non-nil slice when no active variants exist", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)

		// When
		got, err := repo.ListByProduct(ctx, org.ID, product.ID)

		// Then
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("lists active variants in order scoped to organization and product", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		productA := f.NewProduct(t, org, principal)
		productB := f.NewProduct(t, org, principal)
		otherOrgProduct := f.NewProduct(t, otherOrg, principal)

		first := f.NewProductVariant(t, productA)
		second := f.NewProductVariant(t, productA)
		deleted := f.NewProductVariant(t, productA)
		f.NewProductVariant(t, productB)
		f.NewProductVariant(t, otherOrgProduct)

		require.NoError(t, repo.SoftDelete(ctx, org.ID, productA.ID, deleted.ID))

		// When
		got, err := repo.ListByProduct(ctx, org.ID, productA.ID)

		// Then
		require.NoError(t, err)
		require.Len(t, got, 2)
		require.Equal(t, []string{first.ID, second.ID}, []string{got[0].ID, got[1].ID})
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		_, err := repo.ListByProduct(ctx, org.ID, "not-a-uuid")

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)

		// When
		_, err = repo.ListByProduct(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_Find(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("finds active variant and enforces scoping and soft delete", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		productA := f.NewProduct(t, org, principal)
		productB := f.NewProduct(t, org, principal)

		active := f.NewProductVariant(t, productA)
		deleted := f.NewProductVariant(t, productA)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, productA.ID, deleted.ID))

		// When
		got, err := repo.Find(ctx, org.ID, productA.ID, active.ID)

		// Then
		require.NoError(t, err)
		require.Equal(t, active.ID, got.ID)

		tests := []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "missing id", orgID: org.ID, productID: productA.ID, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: productA.ID, variantID: active.ID},
			{name: "wrong product", orgID: org.ID, productID: productB.ID, variantID: active.ID},
			{name: "soft deleted", orgID: org.ID, productID: productA.ID, variantID: deleted.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Find(ctx, tc.orgID, tc.productID, tc.variantID)

				// Then
				require.ErrorIs(t, err, domain.ErrProductVariantNotFound)
			})
		}
	})

	t.Run("reads uncommitted variant inside transaction", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)
		rollbackErr := errors.New("rollback")

		// When
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			created, err := repo.Create(txCtx, domain.ProductVariant{
				OrganizationID: org.ID,
				ProductID:      product.ID,
				Name:           "Tx Variant",
				Price:          1000,
				Currency:       "IDR",
				Stock:          1,
				SKU:            "tx-find",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      principal.ID,
			})
			require.NoError(t, err)

			got, err := repo.Find(txCtx, org.ID, product.ID, created.ID)
			require.NoError(t, err)
			require.Equal(t, created.ID, got.ID)

			_, outsideErr := repo.Find(ctx, org.ID, product.ID, created.ID)
			require.ErrorIs(t, outsideErr, domain.ErrProductVariantNotFound)
			return rollbackErr
		})

		// Then
		require.ErrorIs(t, err, rollbackErr)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		_, err := repo.Find(ctx, org.ID, "00000000-0000-0000-0000-000000000099", "not-a-uuid")

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)

		// When
		_, err = repo.Find(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099", "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_FindAny(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	ctx := context.Background()

	t.Run("finds active and soft-deleted variants within scope", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		productA := f.NewProduct(t, org, principal)
		productB := f.NewProduct(t, org, principal)

		active := f.NewProductVariant(t, productA)
		deleted := f.NewProductVariant(t, productA)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, productA.ID, deleted.ID))

		// When
		gotActive, err := repo.FindAny(ctx, org.ID, productA.ID, active.ID)

		// Then
		require.NoError(t, err)
		require.Nil(t, gotActive.DeletedAt)

		// When
		gotDeleted, err := repo.FindAny(ctx, org.ID, productA.ID, deleted.ID)

		// Then
		require.NoError(t, err)
		require.NotNil(t, gotDeleted.DeletedAt)

		tests := []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "missing id", orgID: org.ID, productID: productA.ID, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: productA.ID, variantID: deleted.ID},
			{name: "wrong product", orgID: org.ID, productID: productB.ID, variantID: deleted.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.FindAny(ctx, tc.orgID, tc.productID, tc.variantID)

				// Then
				require.ErrorIs(t, err, domain.ErrProductVariantNotFound)
			})
		}
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		_, err := repo.FindAny(ctx, org.ID, "00000000-0000-0000-0000-000000000099", "not-a-uuid")

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)

		// When
		_, err = repo.FindAny(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099", "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_Update(t *testing.T) {
	// Given
	description := "Updated description"
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	ctx := context.Background()

	t.Run("updates mutable fields and updated_at", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)
		created := f.NewProductVariant(t, product)

		time.Sleep(5 * time.Millisecond)

		// When
		updated, err := repo.Update(ctx, domain.ProductVariant{
			ID:             created.ID,
			OrganizationID: org.ID,
			ProductID:      product.ID,
			Name:           "Updated",
			Description:    &description,
			Price:          25000,
			Currency:       "USD",
			Stock:          42,
			SKU:            "updated-sku",
			Status:         domain.CatalogueStatusInactive,
		})

		// Then
		require.NoError(t, err)
		require.Equal(t, "Updated", updated.Name)
		require.Equal(t, &description, updated.Description)
		require.Equal(t, int64(25000), updated.Price)
		require.Equal(t, "USD", updated.Currency)
		require.Equal(t, 42, updated.Stock)
		require.Equal(t, "updated-sku", updated.SKU)
		require.Equal(t, domain.CatalogueStatusInactive, updated.Status)
		require.True(t, updated.UpdatedAt.After(created.UpdatedAt) || updated.UpdatedAt.Equal(created.UpdatedAt))

		// When
		cleared, err := repo.Update(ctx, domain.ProductVariant{
			ID: updated.ID, OrganizationID: org.ID, ProductID: product.ID,
			Name: updated.Name, Price: updated.Price, Currency: updated.Currency,
			Stock: updated.Stock, SKU: updated.SKU, Status: updated.Status,
		})

		// Then
		require.NoError(t, err)
		require.Nil(t, cleared.Description)
	})

	t.Run("returns SKU conflict on collision without modifying row", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)
		first := f.NewProductVariant(t, product)
		second := f.NewProductVariant(t, product)

		// When
		_, err := repo.Update(ctx, domain.ProductVariant{
			ID:             second.ID,
			OrganizationID: org.ID,
			ProductID:      product.ID,
			Name:           "Changed",
			Price:          9999,
			Currency:       "IDR",
			Stock:          1,
			SKU:            first.SKU,
			Status:         domain.CatalogueStatusActive,
		})

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)

		persisted, err := repo.Find(ctx, org.ID, product.ID, second.ID)
		require.NoError(t, err)
		require.Equal(t, second.Name, persisted.Name)
		require.Equal(t, second.SKU, persisted.SKU)
	})

	t.Run("returns not found for missing, cross-org, cross-product, or soft-deleted variant", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		productA := f.NewProduct(t, org, principal)
		productB := f.NewProduct(t, org, principal)

		active := f.NewProductVariant(t, productA)
		deleted := f.NewProductVariant(t, productA)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, productA.ID, deleted.ID))

		tests := []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "missing id", orgID: org.ID, productID: productA.ID, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: productA.ID, variantID: active.ID},
			{name: "wrong product", orgID: org.ID, productID: productB.ID, variantID: active.ID},
			{name: "soft deleted", orgID: org.ID, productID: productA.ID, variantID: deleted.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Update(ctx, domain.ProductVariant{
					ID:             tc.variantID,
					OrganizationID: tc.orgID,
					ProductID:      tc.productID,
					Name:           "Mutated",
					Price:          1000,
					Currency:       "IDR",
					Stock:          1,
					SKU:            "mutated-" + tc.name,
					Status:         domain.CatalogueStatusActive,
				})

				// Then
				require.ErrorIs(t, err, domain.ErrProductVariantNotFound)
			})
		}
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)
		created := f.NewProductVariant(t, product)

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		tests := []struct {
			name    string
			ctx     context.Context
			variant domain.ProductVariant
		}{
			{
				name: "negative price",
				ctx:  ctx,
				variant: domain.ProductVariant{
					ID:             created.ID,
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Valid",
					Price:          -1,
					Currency:       "IDR",
					Stock:          0,
					SKU:            created.SKU,
					Status:         domain.CatalogueStatusActive,
				},
			},
			{
				name: "negative stock",
				ctx:  ctx,
				variant: domain.ProductVariant{
					ID:             created.ID,
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Valid",
					Price:          0,
					Currency:       "IDR",
					Stock:          -1,
					SKU:            created.SKU,
					Status:         domain.CatalogueStatusActive,
				},
			},
			{
				name: "invalid status",
				ctx:  ctx,
				variant: domain.ProductVariant{
					ID:             created.ID,
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Valid",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            created.SKU,
					Status:         domain.CatalogueStatus("archived"),
				},
			},
			{
				name: "invalid uuid",
				ctx:  ctx,
				variant: domain.ProductVariant{
					ID:             "not-a-uuid",
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Valid",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            created.SKU,
					Status:         domain.CatalogueStatusActive,
				},
			},
			{
				name: "cancelled context",
				ctx:  cancelledCtx,
				variant: domain.ProductVariant{
					ID:             created.ID,
					OrganizationID: org.ID,
					ProductID:      product.ID,
					Name:           "Valid",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            created.SKU,
					Status:         domain.CatalogueStatusActive,
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Update(tc.ctx, tc.variant)

				// Then
				require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
			})
		}
	})
}

func TestRepository_SoftDelete(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("soft deletes active variant and rejects repeat or cross-scope deletes", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		productA := f.NewProduct(t, org, principal)
		productB := f.NewProduct(t, org, principal)
		created := f.NewProductVariant(t, productA)

		// When
		deleteErr := repo.SoftDelete(ctx, org.ID, productA.ID, created.ID)

		// Then
		require.NoError(t, deleteErr)

		_, err := repo.Find(ctx, org.ID, productA.ID, created.ID)
		require.ErrorIs(t, err, domain.ErrProductVariantNotFound)

		anyVariant, err := repo.FindAny(ctx, org.ID, productA.ID, created.ID)
		require.NoError(t, err)
		require.NotNil(t, anyVariant.DeletedAt)

		tests := []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "already soft deleted", orgID: org.ID, productID: productA.ID, variantID: created.ID},
			{name: "missing id", orgID: org.ID, productID: productA.ID, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: productA.ID, variantID: created.ID},
			{name: "wrong product", orgID: org.ID, productID: productB.ID, variantID: created.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				deleteErr := repo.SoftDelete(ctx, tc.orgID, tc.productID, tc.variantID)

				// Then
				require.ErrorIs(t, deleteErr, domain.ErrProductVariantNotFound)
			})
		}
	})

	t.Run("rolls back soft delete on transaction failure", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)
		created := f.NewProductVariant(t, product)
		rollbackErr := errors.New("rollback")

		// When
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.SoftDelete(txCtx, org.ID, product.ID, created.ID))
			return rollbackErr
		})

		// Then
		require.ErrorIs(t, err, rollbackErr)

		persisted, err := repo.Find(ctx, org.ID, product.ID, created.ID)
		require.NoError(t, err)
		require.Nil(t, persisted.DeletedAt)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		deleteErr := repo.SoftDelete(ctx, org.ID, "00000000-0000-0000-0000-000000000099", "not-a-uuid")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductVariantStorageFailed)

		// When
		deleteErr = repo.SoftDelete(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099", "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_SoftDeleteByProduct(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("soft deletes only active variants of target product and returns their IDs", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		productA := f.NewProduct(t, org, principal)
		productB := f.NewProduct(t, org, principal)
		otherOrgProduct := f.NewProduct(t, otherOrg, principal)

		v1 := f.NewProductVariant(t, productA)
		v2 := f.NewProductVariant(t, productA)
		alreadyDeleted := f.NewProductVariant(t, productA)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, productA.ID, alreadyDeleted.ID))
		otherProductVariant := f.NewProductVariant(t, productB)
		otherOrgVariant := f.NewProductVariant(t, otherOrgProduct)

		// When
		ids, err := repo.SoftDeleteByProduct(ctx, org.ID, productA.ID)

		// Then
		require.NoError(t, err)
		require.ElementsMatch(t, []string{v1.ID, v2.ID}, ids)

		// Calling again returns empty non-nil slice.

		// When
		again, err := repo.SoftDeleteByProduct(ctx, org.ID, productA.ID)

		// Then
		require.NoError(t, err)
		require.NotNil(t, again)
		require.Empty(t, again)

		// Unrelated variants remain active.
		_, err = repo.Find(ctx, org.ID, productB.ID, otherProductVariant.ID)
		require.NoError(t, err)
		_, err = repo.Find(ctx, otherOrg.ID, otherOrgProduct.ID, otherOrgVariant.ID)
		require.NoError(t, err)
	})

	t.Run("rolls back on transaction failure", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)
		v1 := f.NewProductVariant(t, product)
		rollbackErr := errors.New("rollback")

		// When
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			ids, err := repo.SoftDeleteByProduct(txCtx, org.ID, product.ID)
			require.NoError(t, err)
			require.Equal(t, []string{v1.ID}, ids)
			return rollbackErr
		})

		// Then
		require.ErrorIs(t, err, rollbackErr)

		persisted, err := repo.Find(ctx, org.ID, product.ID, v1.ID)
		require.NoError(t, err)
		require.Nil(t, persisted.DeletedAt)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		_, err := repo.SoftDeleteByProduct(ctx, org.ID, "not-a-uuid")

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)

		// When
		_, err = repo.SoftDeleteByProduct(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_PermanentDelete(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("requires soft delete and enforces scoping", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		productA := f.NewProduct(t, org, principal)
		productB := f.NewProduct(t, org, principal)
		created := f.NewProductVariant(t, productA)

		// Active variant cannot be permanently deleted.

		// When
		deleteErr := repo.PermanentDelete(ctx, org.ID, productA.ID, created.ID)

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductVariantNotFound)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE id = $1`, created.ID))

		require.NoError(t, repo.SoftDelete(ctx, org.ID, productA.ID, created.ID))

		tests := []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "missing id", orgID: org.ID, productID: productA.ID, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: productA.ID, variantID: created.ID},
			{name: "wrong product", orgID: org.ID, productID: productB.ID, variantID: created.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				deleteErr := repo.PermanentDelete(ctx, tc.orgID, tc.productID, tc.variantID)

				// Then
				require.ErrorIs(t, deleteErr, domain.ErrProductVariantNotFound)
			})
		}
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE id = $1`, created.ID))

		// When
		deleteErr = repo.PermanentDelete(ctx, org.ID, productA.ID, created.ID)

		// Then
		require.NoError(t, deleteErr)
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE id = $1`, created.ID))
	})

	t.Run("rolls back permanent delete on transaction failure", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		product := f.NewProduct(t, org, principal)
		created := f.NewProductVariant(t, product)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, product.ID, created.ID))

		rollbackErr := errors.New("rollback")

		// When
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.PermanentDelete(txCtx, org.ID, product.ID, created.ID))
			return rollbackErr
		})

		// Then
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE id = $1`, created.ID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		deleteErr := repo.PermanentDelete(ctx, org.ID, "00000000-0000-0000-0000-000000000099", "not-a-uuid")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductVariantStorageFailed)

		// When
		deleteErr = repo.PermanentDelete(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099", "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductVariantStorageFailed)
	})
}
