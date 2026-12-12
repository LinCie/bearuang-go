//go:build integration

package variant_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bearuang/internal/database"
	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/variant"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestRepository_Create(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("inserts variant for active product", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-create-ok")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Coffee", false)

		created, err := repo.Create(ctx, domain.ProductVariant{
			OrganizationID: orgID,
			ProductID:      productID,
			Name:           "Large",
			Price:          15000,
			Currency:       "IDR",
			Stock:          10,
			SKU:            "coffee-large",
			Status:         domain.CatalogueStatusActive,
			CreatedBy:      principalID,
		})
		require.NoError(t, err)
		require.NotEmpty(t, created.ID)
		require.Equal(t, orgID, created.OrganizationID)
		require.Equal(t, productID, created.ProductID)
		require.Equal(t, "Large", created.Name)
		require.Equal(t, int64(15000), created.Price)
		require.Equal(t, "IDR", created.Currency)
		require.Equal(t, 10, created.Stock)
		require.Equal(t, "coffee-large", created.SKU)
		require.Equal(t, domain.CatalogueStatusActive, created.Status)
		require.Equal(t, principalID, created.CreatedBy)
		require.False(t, created.CreatedAt.IsZero())
		require.False(t, created.UpdatedAt.IsZero())
		require.Nil(t, created.DeletedAt)
	})

	t.Run("returns product not found when parent product is missing, cross-org, or soft-deleted", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-create-parent")
		otherOrgID := fixture.SeedOrganization(t, db, "var-create-other-parent")
		principalID := fixture.SeedPrincipal(t, db)
		otherProductID := fixture.SeedProduct(t, db, otherOrgID, principalID, "Other Org Product", false)
		deletedProductID := fixture.SeedProduct(t, db, orgID, principalID, "Deleted Product", true)

		for _, tc := range []struct {
			name      string
			productID string
		}{
			{name: "missing product", productID: "00000000-0000-0000-0000-000000000099"},
			{name: "cross-organization product", productID: otherProductID},
			{name: "soft-deleted product", productID: deletedProductID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Create(ctx, domain.ProductVariant{
					OrganizationID: orgID,
					ProductID:      tc.productID,
					Name:           "Orphan",
					Price:          1000,
					Currency:       "IDR",
					Stock:          1,
					SKU:            "orphan-" + tc.name,
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principalID,
				})
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("enforces SKU uniqueness per organization including soft-deleted rows", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-create-sku")
		otherOrgID := fixture.SeedOrganization(t, db, "var-create-sku-other")
		principalID := fixture.SeedPrincipal(t, db)
		productA := fixture.SeedProduct(t, db, orgID, principalID, "Product A", false)
		productB := fixture.SeedProduct(t, db, orgID, principalID, "Product B", false)
		otherOrgProduct := fixture.SeedProduct(t, db, otherOrgID, principalID, "Other Product", false)

		first := createVariant(t, repo, orgID, productA, principalID, "First", "shared-sku")

		// Same product, same org -> SKU conflict.
		_, err := repo.Create(ctx, domain.ProductVariant{
			OrganizationID: orgID,
			ProductID:      productA,
			Name:           "Dup Same Product",
			Price:          1000,
			Currency:       "IDR",
			Stock:          1,
			SKU:            "shared-sku",
			Status:         domain.CatalogueStatusActive,
			CreatedBy:      principalID,
		})
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)

		// Different product, same org -> SKU conflict.
		_, err = repo.Create(ctx, domain.ProductVariant{
			OrganizationID: orgID,
			ProductID:      productB,
			Name:           "Dup Other Product",
			Price:          1000,
			Currency:       "IDR",
			Stock:          1,
			SKU:            "shared-sku",
			Status:         domain.CatalogueStatusActive,
			CreatedBy:      principalID,
		})
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)

		// Soft-deleted variant still reserves (organization_id, sku).
		require.NoError(t, repo.SoftDelete(ctx, orgID, productA, first.ID))
		_, err = repo.Create(ctx, domain.ProductVariant{
			OrganizationID: orgID,
			ProductID:      productA,
			Name:           "Dup Soft Deleted",
			Price:          1000,
			Currency:       "IDR",
			Stock:          1,
			SKU:            "shared-sku",
			Status:         domain.CatalogueStatusActive,
			CreatedBy:      principalID,
		})
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)

		// Different organization can reuse the same SKU.
		otherOrgVariant := createVariant(t, repo, otherOrgID, otherOrgProduct, principalID, "Other Org", "shared-sku")
		require.Equal(t, "shared-sku", otherOrgVariant.SKU)
	})

	t.Run("sees uncommitted parent product and rolls back inside transaction", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-create-tx")
		principalID := fixture.SeedPrincipal(t, db)
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			executor := database.ExecutorFor(txCtx, db)
			var txProductID string
			err := executor.QueryRowxContext(
				txCtx,
				`INSERT INTO products (organization_id, name, status, created_by) VALUES ($1, 'Tx Product', 'active', $2) RETURNING id`,
				orgID,
				principalID,
			).Scan(&txProductID)
			require.NoError(t, err)

			created, err := repo.Create(txCtx, domain.ProductVariant{
				OrganizationID: orgID,
				ProductID:      txProductID,
				Name:           "Tx Variant",
				Price:          2000,
				Currency:       "IDR",
				Stock:          3,
				SKU:            "tx-variant",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      principalID,
			})
			require.NoError(t, err)
			require.Equal(t, txProductID, created.ProductID)
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE organization_id = $1`, orgID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-create-errors")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Valid Product", false)

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name    string
			ctx     context.Context
			variant domain.ProductVariant
		}{
			{
				name: "negative price check constraint",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: orgID,
					ProductID:      productID,
					Name:           "Neg Price",
					Price:          -1,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "neg-price",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principalID,
				},
			},
			{
				name: "negative stock check constraint",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: orgID,
					ProductID:      productID,
					Name:           "Neg Stock",
					Price:          0,
					Currency:       "IDR",
					Stock:          -1,
					SKU:            "neg-stock",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principalID,
				},
			},
			{
				name: "invalid status check constraint",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: orgID,
					ProductID:      productID,
					Name:           "Bad Status",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "bad-status",
					Status:         domain.CatalogueStatus("archived"),
					CreatedBy:      principalID,
				},
			},
			{
				name: "missing principal foreign key",
				ctx:  ctx,
				variant: domain.ProductVariant{
					OrganizationID: orgID,
					ProductID:      productID,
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
					OrganizationID: orgID,
					ProductID:      "not-a-uuid",
					Name:           "Bad UUID",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "bad-uuid",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principalID,
				},
			},
			{
				name: "cancelled context",
				ctx:  cancelledCtx,
				variant: domain.ProductVariant{
					OrganizationID: orgID,
					ProductID:      productID,
					Name:           "Cancelled",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            "cancelled",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principalID,
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Create(tc.ctx, tc.variant)
				require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
			})
		}
	})
}

func TestRepository_ListByProduct(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := variant.NewRepository(db)
	ctx := context.Background()

	t.Run("returns empty non-nil slice when no active variants exist", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-list-empty")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Empty", false)

		got, err := repo.ListByProduct(ctx, orgID, productID)
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("lists active variants in order scoped to organization and product", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-list-scoped")
		otherOrgID := fixture.SeedOrganization(t, db, "var-list-other-org")
		principalID := fixture.SeedPrincipal(t, db)
		productA := fixture.SeedProduct(t, db, orgID, principalID, "Product A", false)
		productB := fixture.SeedProduct(t, db, orgID, principalID, "Product B", false)
		otherOrgProduct := fixture.SeedProduct(t, db, otherOrgID, principalID, "Other Org Product", false)

		first := createVariant(t, repo, orgID, productA, principalID, "First", "list-1")
		second := createVariant(t, repo, orgID, productA, principalID, "Second", "list-2")
		deleted := createVariant(t, repo, orgID, productA, principalID, "Deleted", "list-del")
		_ = createVariant(t, repo, orgID, productB, principalID, "Other Product", "list-other-prod")
		_ = createVariant(t, repo, otherOrgID, otherOrgProduct, principalID, "Other Org", "list-other-org")

		require.NoError(t, repo.SoftDelete(ctx, orgID, productA, deleted.ID))

		got, err := repo.ListByProduct(ctx, orgID, productA)
		require.NoError(t, err)
		require.Len(t, got, 2)
		require.Equal(t, []string{first.ID, second.ID}, []string{got[0].ID, got[1].ID})
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-list-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		_, err := repo.ListByProduct(ctx, orgID, "not-a-uuid")
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)

		_, err = repo.ListByProduct(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099")
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_Find(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("finds active variant and enforces scoping and soft delete", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-find-main")
		otherOrgID := fixture.SeedOrganization(t, db, "var-find-other")
		principalID := fixture.SeedPrincipal(t, db)
		productA := fixture.SeedProduct(t, db, orgID, principalID, "Product A", false)
		productB := fixture.SeedProduct(t, db, orgID, principalID, "Product B", false)

		active := createVariant(t, repo, orgID, productA, principalID, "Active", "find-active")
		deleted := createVariant(t, repo, orgID, productA, principalID, "Deleted", "find-deleted")
		require.NoError(t, repo.SoftDelete(ctx, orgID, productA, deleted.ID))

		got, err := repo.Find(ctx, orgID, productA, active.ID)
		require.NoError(t, err)
		require.Equal(t, active.ID, got.ID)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "missing id", orgID: orgID, productID: productA, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: productA, variantID: active.ID},
			{name: "wrong product", orgID: orgID, productID: productB, variantID: active.ID},
			{name: "soft deleted", orgID: orgID, productID: productA, variantID: deleted.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Find(ctx, tc.orgID, tc.productID, tc.variantID)
				require.ErrorIs(t, err, domain.ErrProductVariantNotFound)
			})
		}
	})

	t.Run("reads uncommitted variant inside transaction", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-find-tx")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Tx Find Product", false)
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			created, err := repo.Create(txCtx, domain.ProductVariant{
				OrganizationID: orgID,
				ProductID:      productID,
				Name:           "Tx Variant",
				Price:          1000,
				Currency:       "IDR",
				Stock:          1,
				SKU:            "tx-find",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      principalID,
			})
			require.NoError(t, err)

			got, err := repo.Find(txCtx, orgID, productID, created.ID)
			require.NoError(t, err)
			require.Equal(t, created.ID, got.ID)

			_, outsideErr := repo.Find(ctx, orgID, productID, created.ID)
			require.ErrorIs(t, outsideErr, domain.ErrProductVariantNotFound)
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-find-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		_, err := repo.Find(ctx, orgID, "00000000-0000-0000-0000-000000000099", "not-a-uuid")
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)

		_, err = repo.Find(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099", "00000000-0000-0000-0000-000000000099")
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_FindAny(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := variant.NewRepository(db)
	ctx := context.Background()

	t.Run("finds active and soft-deleted variants within scope", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-find-any")
		otherOrgID := fixture.SeedOrganization(t, db, "var-find-any-other")
		principalID := fixture.SeedPrincipal(t, db)
		productA := fixture.SeedProduct(t, db, orgID, principalID, "Product A", false)
		productB := fixture.SeedProduct(t, db, orgID, principalID, "Product B", false)

		active := createVariant(t, repo, orgID, productA, principalID, "Active", "any-active")
		deleted := createVariant(t, repo, orgID, productA, principalID, "Deleted", "any-deleted")
		require.NoError(t, repo.SoftDelete(ctx, orgID, productA, deleted.ID))

		gotActive, err := repo.FindAny(ctx, orgID, productA, active.ID)
		require.NoError(t, err)
		require.Nil(t, gotActive.DeletedAt)

		gotDeleted, err := repo.FindAny(ctx, orgID, productA, deleted.ID)
		require.NoError(t, err)
		require.NotNil(t, gotDeleted.DeletedAt)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "missing id", orgID: orgID, productID: productA, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: productA, variantID: deleted.ID},
			{name: "wrong product", orgID: orgID, productID: productB, variantID: deleted.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.FindAny(ctx, tc.orgID, tc.productID, tc.variantID)
				require.ErrorIs(t, err, domain.ErrProductVariantNotFound)
			})
		}
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-find-any-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		_, err := repo.FindAny(ctx, orgID, "00000000-0000-0000-0000-000000000099", "not-a-uuid")
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)

		_, err = repo.FindAny(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099", "00000000-0000-0000-0000-000000000099")
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_Update(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := variant.NewRepository(db)
	ctx := context.Background()

	t.Run("updates mutable fields and updated_at", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-update-ok")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Product", false)
		created := createVariant(t, repo, orgID, productID, principalID, "Original", "orig-sku")

		time.Sleep(5 * time.Millisecond)
		updated, err := repo.Update(ctx, domain.ProductVariant{
			ID:             created.ID,
			OrganizationID: orgID,
			ProductID:      productID,
			Name:           "Updated",
			Price:          25000,
			Currency:       "USD",
			Stock:          42,
			SKU:            "updated-sku",
			Status:         domain.CatalogueStatusInactive,
		})
		require.NoError(t, err)
		require.Equal(t, "Updated", updated.Name)
		require.Equal(t, int64(25000), updated.Price)
		require.Equal(t, "USD", updated.Currency)
		require.Equal(t, 42, updated.Stock)
		require.Equal(t, "updated-sku", updated.SKU)
		require.Equal(t, domain.CatalogueStatusInactive, updated.Status)
		require.True(t, updated.UpdatedAt.After(created.UpdatedAt) || updated.UpdatedAt.Equal(created.UpdatedAt))
	})

	t.Run("returns SKU conflict on collision without modifying row", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-update-sku")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Product", false)
		first := createVariant(t, repo, orgID, productID, principalID, "First", "sku-one")
		second := createVariant(t, repo, orgID, productID, principalID, "Second", "sku-two")

		_, err := repo.Update(ctx, domain.ProductVariant{
			ID:             second.ID,
			OrganizationID: orgID,
			ProductID:      productID,
			Name:           "Changed",
			Price:          9999,
			Currency:       "IDR",
			Stock:          1,
			SKU:            first.SKU,
			Status:         domain.CatalogueStatusActive,
		})
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)

		persisted, err := repo.Find(ctx, orgID, productID, second.ID)
		require.NoError(t, err)
		require.Equal(t, "Second", persisted.Name)
		require.Equal(t, "sku-two", persisted.SKU)
	})

	t.Run("returns not found for missing, cross-org, cross-product, or soft-deleted variant", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-update-nf")
		otherOrgID := fixture.SeedOrganization(t, db, "var-update-nf-other")
		principalID := fixture.SeedPrincipal(t, db)
		productA := fixture.SeedProduct(t, db, orgID, principalID, "Product A", false)
		productB := fixture.SeedProduct(t, db, orgID, principalID, "Product B", false)

		active := createVariant(t, repo, orgID, productA, principalID, "Active", "upd-active")
		deleted := createVariant(t, repo, orgID, productA, principalID, "Deleted", "upd-deleted")
		require.NoError(t, repo.SoftDelete(ctx, orgID, productA, deleted.ID))

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "missing id", orgID: orgID, productID: productA, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: productA, variantID: active.ID},
			{name: "wrong product", orgID: orgID, productID: productB, variantID: active.ID},
			{name: "soft deleted", orgID: orgID, productID: productA, variantID: deleted.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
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
				require.ErrorIs(t, err, domain.ErrProductVariantNotFound)
			})
		}
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-update-errors")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Product", false)
		created := createVariant(t, repo, orgID, productID, principalID, "Valid", "upd-valid")

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name    string
			ctx     context.Context
			variant domain.ProductVariant
		}{
			{
				name: "negative price",
				ctx:  ctx,
				variant: domain.ProductVariant{
					ID:             created.ID,
					OrganizationID: orgID,
					ProductID:      productID,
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
					OrganizationID: orgID,
					ProductID:      productID,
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
					OrganizationID: orgID,
					ProductID:      productID,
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
					OrganizationID: orgID,
					ProductID:      productID,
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
					OrganizationID: orgID,
					ProductID:      productID,
					Name:           "Valid",
					Price:          0,
					Currency:       "IDR",
					Stock:          0,
					SKU:            created.SKU,
					Status:         domain.CatalogueStatusActive,
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Update(tc.ctx, tc.variant)
				require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
			})
		}
	})
}

func TestRepository_SoftDelete(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("soft deletes active variant and rejects repeat or cross-scope deletes", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-sd-main")
		otherOrgID := fixture.SeedOrganization(t, db, "var-sd-other")
		principalID := fixture.SeedPrincipal(t, db)
		productA := fixture.SeedProduct(t, db, orgID, principalID, "Product A", false)
		productB := fixture.SeedProduct(t, db, orgID, principalID, "Product B", false)
		created := createVariant(t, repo, orgID, productA, principalID, "To Delete", "sd-1")

		require.NoError(t, repo.SoftDelete(ctx, orgID, productA, created.ID))

		_, err := repo.Find(ctx, orgID, productA, created.ID)
		require.ErrorIs(t, err, domain.ErrProductVariantNotFound)

		anyVariant, err := repo.FindAny(ctx, orgID, productA, created.ID)
		require.NoError(t, err)
		require.NotNil(t, anyVariant.DeletedAt)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "already soft deleted", orgID: orgID, productID: productA, variantID: created.ID},
			{name: "missing id", orgID: orgID, productID: productA, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: productA, variantID: created.ID},
			{name: "wrong product", orgID: orgID, productID: productB, variantID: created.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				require.ErrorIs(t, repo.SoftDelete(ctx, tc.orgID, tc.productID, tc.variantID), domain.ErrProductVariantNotFound)
			})
		}
	})

	t.Run("rolls back soft delete on transaction failure", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-sd-tx")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Product", false)
		created := createVariant(t, repo, orgID, productID, principalID, "Tx SD", "sd-tx")
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.SoftDelete(txCtx, orgID, productID, created.ID))
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)

		persisted, err := repo.Find(ctx, orgID, productID, created.ID)
		require.NoError(t, err)
		require.Nil(t, persisted.DeletedAt)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-sd-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		require.ErrorIs(t, repo.SoftDelete(ctx, orgID, "00000000-0000-0000-0000-000000000099", "not-a-uuid"), domain.ErrProductVariantStorageFailed)
		require.ErrorIs(t, repo.SoftDelete(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099", "00000000-0000-0000-0000-000000000099"), domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_SoftDeleteByProduct(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("soft deletes only active variants of target product and returns their IDs", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-sdp-main")
		otherOrgID := fixture.SeedOrganization(t, db, "var-sdp-other")
		principalID := fixture.SeedPrincipal(t, db)
		productA := fixture.SeedProduct(t, db, orgID, principalID, "Product A", false)
		productB := fixture.SeedProduct(t, db, orgID, principalID, "Product B", false)
		otherOrgProduct := fixture.SeedProduct(t, db, otherOrgID, principalID, "Other Org", false)

		v1 := createVariant(t, repo, orgID, productA, principalID, "V1", "sdp-1")
		v2 := createVariant(t, repo, orgID, productA, principalID, "V2", "sdp-2")
		alreadyDeleted := createVariant(t, repo, orgID, productA, principalID, "V3", "sdp-3")
		require.NoError(t, repo.SoftDelete(ctx, orgID, productA, alreadyDeleted.ID))
		otherProductVariant := createVariant(t, repo, orgID, productB, principalID, "Other Prod", "sdp-other-prod")
		otherOrgVariant := createVariant(t, repo, otherOrgID, otherOrgProduct, principalID, "Other Org", "sdp-other-org")

		ids, err := repo.SoftDeleteByProduct(ctx, orgID, productA)
		require.NoError(t, err)
		require.ElementsMatch(t, []string{v1.ID, v2.ID}, ids)

		// Calling again returns empty non-nil slice.
		again, err := repo.SoftDeleteByProduct(ctx, orgID, productA)
		require.NoError(t, err)
		require.NotNil(t, again)
		require.Empty(t, again)

		// Unrelated variants remain active.
		_, err = repo.Find(ctx, orgID, productB, otherProductVariant.ID)
		require.NoError(t, err)
		_, err = repo.Find(ctx, otherOrgID, otherOrgProduct, otherOrgVariant.ID)
		require.NoError(t, err)
	})

	t.Run("rolls back on transaction failure", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-sdp-tx")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Product", false)
		v1 := createVariant(t, repo, orgID, productID, principalID, "V1", "sdp-tx-1")
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			ids, err := repo.SoftDeleteByProduct(txCtx, orgID, productID)
			require.NoError(t, err)
			require.Equal(t, []string{v1.ID}, ids)
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)

		persisted, err := repo.Find(ctx, orgID, productID, v1.ID)
		require.NoError(t, err)
		require.Nil(t, persisted.DeletedAt)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-sdp-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		_, err := repo.SoftDeleteByProduct(ctx, orgID, "not-a-uuid")
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)

		_, err = repo.SoftDeleteByProduct(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099")
		require.ErrorIs(t, err, domain.ErrProductVariantStorageFailed)
	})
}

func TestRepository_PermanentDelete(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := variant.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("requires soft delete and enforces scoping", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-pd-main")
		otherOrgID := fixture.SeedOrganization(t, db, "var-pd-other")
		principalID := fixture.SeedPrincipal(t, db)
		productA := fixture.SeedProduct(t, db, orgID, principalID, "Product A", false)
		productB := fixture.SeedProduct(t, db, orgID, principalID, "Product B", false)
		created := createVariant(t, repo, orgID, productA, principalID, "To Perm Delete", "pd-1")

		// Active variant cannot be permanently deleted.
		require.ErrorIs(t, repo.PermanentDelete(ctx, orgID, productA, created.ID), domain.ErrProductVariantNotFound)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE id = $1`, created.ID))

		require.NoError(t, repo.SoftDelete(ctx, orgID, productA, created.ID))

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
			variantID string
		}{
			{name: "missing id", orgID: orgID, productID: productA, variantID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: productA, variantID: created.ID},
			{name: "wrong product", orgID: orgID, productID: productB, variantID: created.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				require.ErrorIs(t, repo.PermanentDelete(ctx, tc.orgID, tc.productID, tc.variantID), domain.ErrProductVariantNotFound)
			})
		}
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE id = $1`, created.ID))

		require.NoError(t, repo.PermanentDelete(ctx, orgID, productA, created.ID))
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE id = $1`, created.ID))
	})

	t.Run("rolls back permanent delete on transaction failure", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-pd-tx")
		principalID := fixture.SeedPrincipal(t, db)
		productID := fixture.SeedProduct(t, db, orgID, principalID, "Product", false)
		created := createVariant(t, repo, orgID, productID, principalID, "Tx PD", "pd-tx")
		require.NoError(t, repo.SoftDelete(ctx, orgID, productID, created.ID))

		rollbackErr := errors.New("rollback")
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.PermanentDelete(txCtx, orgID, productID, created.ID))
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE id = $1`, created.ID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "var-pd-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		require.ErrorIs(t, repo.PermanentDelete(ctx, orgID, "00000000-0000-0000-0000-000000000099", "not-a-uuid"), domain.ErrProductVariantStorageFailed)
		require.ErrorIs(t, repo.PermanentDelete(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099", "00000000-0000-0000-0000-000000000099"), domain.ErrProductVariantStorageFailed)
	})
}

func createVariant(t *testing.T, repo interface {
	Create(context.Context, domain.ProductVariant) (domain.ProductVariant, error)
}, orgID, productID, principalID, name, sku string) domain.ProductVariant {
	t.Helper()

	created, err := repo.Create(context.Background(), domain.ProductVariant{
		OrganizationID: orgID,
		ProductID:      productID,
		Name:           name,
		Price:          10000,
		Currency:       "IDR",
		Stock:          5,
		SKU:            sku,
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      principalID,
	})
	require.NoError(t, err)
	return created
}
