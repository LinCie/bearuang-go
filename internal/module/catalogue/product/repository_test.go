//go:build integration

package product_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bearuang/internal/database"
	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/product"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestRepository_Create(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("inserts active and inactive products", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "create-success")
		principalID := fixture.SeedPrincipal(t, db)

		for _, tc := range []struct {
			name   string
			status domain.CatalogueStatus
		}{
			{name: "Espresso", status: domain.CatalogueStatusActive},
			{name: "Seasonal Blend", status: domain.CatalogueStatusInactive},
		} {
			t.Run(string(tc.status), func(t *testing.T) {
				created, err := repo.Create(ctx, domain.Product{
					OrganizationID: orgID,
					Name:           tc.name,
					Status:         tc.status,
					CreatedBy:      principalID,
				})
				require.NoError(t, err)
				require.NotEmpty(t, created.ID)
				require.Equal(t, orgID, created.OrganizationID)
				require.Equal(t, tc.name, created.Name)
				require.Equal(t, tc.status, created.Status)
				require.Equal(t, principalID, created.CreatedBy)
				require.False(t, created.CreatedAt.IsZero())
				require.False(t, created.UpdatedAt.IsZero())
				require.Nil(t, created.DeletedAt)
			})
		}
	})

	t.Run("participates in transaction rollback", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "create-tx-rollback")
		principalID := fixture.SeedPrincipal(t, db)
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			created, err := repo.Create(txCtx, domain.Product{
				OrganizationID: orgID,
				Name:           "Rolled Back",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      principalID,
			})
			require.NoError(t, err)
			require.NotEmpty(t, created.ID)
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE organization_id = $1`, orgID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "create-errors")
		principalID := fixture.SeedPrincipal(t, db)

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name    string
			ctx     context.Context
			product domain.Product
		}{
			{
				name: "invalid status check constraint",
				ctx:  ctx,
				product: domain.Product{
					OrganizationID: orgID,
					Name:           "Bad Status",
					Status:         domain.CatalogueStatus("archived"),
					CreatedBy:      principalID,
				},
			},
			{
				name: "missing organization foreign key",
				ctx:  ctx,
				product: domain.Product{
					OrganizationID: "00000000-0000-0000-0000-000000000099",
					Name:           "Missing Org",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principalID,
				},
			},
			{
				name: "missing principal foreign key",
				ctx:  ctx,
				product: domain.Product{
					OrganizationID: orgID,
					Name:           "Missing Principal",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      "00000000-0000-0000-0000-000000000099",
				},
			},
			{
				name: "invalid organization uuid",
				ctx:  ctx,
				product: domain.Product{
					OrganizationID: "not-a-uuid",
					Name:           "Bad UUID",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principalID,
				},
			},
			{
				name: "cancelled context",
				ctx:  cancelledCtx,
				product: domain.Product{
					OrganizationID: orgID,
					Name:           "Cancelled",
					Status:         domain.CatalogueStatusActive,
					CreatedBy:      principalID,
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Create(tc.ctx, tc.product)
				require.ErrorIs(t, err, domain.ErrProductStorageFailed)
			})
		}
	})
}

func TestRepository_List(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("returns empty non-nil slice when organization has no products", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "list-empty")
		got, err := repo.List(ctx, orgID)
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("lists active products in creation order scoped to organization", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "list-scoped")
		otherOrgID := fixture.SeedOrganization(t, db, "list-other-org")
		principalID := fixture.SeedPrincipal(t, db)

		first := createProduct(t, repo, orgID, principalID, "First", domain.CatalogueStatusActive)
		second := createProduct(t, repo, orgID, principalID, "Second", domain.CatalogueStatusInactive)
		deleted := createProduct(t, repo, orgID, principalID, "Deleted", domain.CatalogueStatusActive)
		_ = createProduct(t, repo, otherOrgID, principalID, "Other Org", domain.CatalogueStatusActive)

		require.NoError(t, repo.SoftDelete(ctx, orgID, deleted.ID))

		got, err := repo.List(ctx, orgID)
		require.NoError(t, err)
		require.Len(t, got, 2)
		require.Equal(t, []string{first.ID, second.ID}, []string{got[0].ID, got[1].ID})
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "list-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name  string
			ctx   context.Context
			orgID string
		}{
			{name: "invalid uuid", ctx: ctx, orgID: "not-a-uuid"},
			{name: "cancelled context", ctx: cancelledCtx, orgID: orgID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.List(tc.ctx, tc.orgID)
				require.ErrorIs(t, err, domain.ErrProductStorageFailed)
			})
		}
	})
}

func TestRepository_Find(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("finds active product and respects scoping and soft delete", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "find-main")
		otherOrgID := fixture.SeedOrganization(t, db, "find-other")
		principalID := fixture.SeedPrincipal(t, db)

		active := createProduct(t, repo, orgID, principalID, "Active", domain.CatalogueStatusActive)
		deleted := createProduct(t, repo, orgID, principalID, "Deleted", domain.CatalogueStatusActive)
		require.NoError(t, repo.SoftDelete(ctx, orgID, deleted.ID))

		got, err := repo.Find(ctx, orgID, active.ID)
		require.NoError(t, err)
		require.Equal(t, active.ID, got.ID)
		require.Equal(t, "Active", got.Name)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: orgID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: active.ID},
			{name: "soft deleted", orgID: orgID, productID: deleted.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Find(ctx, tc.orgID, tc.productID)
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("reads uncommitted product inside transaction", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "find-tx")
		principalID := fixture.SeedPrincipal(t, db)
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			created, err := repo.Create(txCtx, domain.Product{
				OrganizationID: orgID,
				Name:           "In Tx",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      principalID,
			})
			require.NoError(t, err)

			got, err := repo.Find(txCtx, orgID, created.ID)
			require.NoError(t, err)
			require.Equal(t, created.ID, got.ID)

			_, outsideErr := repo.Find(ctx, orgID, created.ID)
			require.ErrorIs(t, outsideErr, domain.ErrProductNotFound)
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "find-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name      string
			ctx       context.Context
			orgID     string
			productID string
		}{
			{name: "invalid uuid", ctx: ctx, orgID: orgID, productID: "not-a-uuid"},
			{name: "cancelled context", ctx: cancelledCtx, orgID: orgID, productID: "00000000-0000-0000-0000-000000000099"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Find(tc.ctx, tc.orgID, tc.productID)
				require.ErrorIs(t, err, domain.ErrProductStorageFailed)
			})
		}
	})
}

func TestRepository_FindAny(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("finds active and soft-deleted products within organization", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "find-any-main")
		otherOrgID := fixture.SeedOrganization(t, db, "find-any-other")
		principalID := fixture.SeedPrincipal(t, db)

		active := createProduct(t, repo, orgID, principalID, "Active", domain.CatalogueStatusActive)
		deleted := createProduct(t, repo, orgID, principalID, "Deleted", domain.CatalogueStatusActive)
		require.NoError(t, repo.SoftDelete(ctx, orgID, deleted.ID))

		gotActive, err := repo.FindAny(ctx, orgID, active.ID)
		require.NoError(t, err)
		require.Nil(t, gotActive.DeletedAt)

		gotDeleted, err := repo.FindAny(ctx, orgID, deleted.ID)
		require.NoError(t, err)
		require.NotNil(t, gotDeleted.DeletedAt)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: orgID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: deleted.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.FindAny(ctx, tc.orgID, tc.productID)
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "find-any-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		_, err := repo.FindAny(ctx, orgID, "not-a-uuid")
		require.ErrorIs(t, err, domain.ErrProductStorageFailed)

		_, err = repo.FindAny(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099")
		require.ErrorIs(t, err, domain.ErrProductStorageFailed)
	})
}

func TestRepository_Update(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("updates name, status, and updated_at", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "update-success")
		principalID := fixture.SeedPrincipal(t, db)
		created := createProduct(t, repo, orgID, principalID, "Old Name", domain.CatalogueStatusActive)

		time.Sleep(5 * time.Millisecond)
		updated, err := repo.Update(ctx, domain.Product{
			ID:             created.ID,
			OrganizationID: orgID,
			Name:           "New Name",
			Status:         domain.CatalogueStatusInactive,
		})
		require.NoError(t, err)
		require.Equal(t, created.ID, updated.ID)
		require.Equal(t, "New Name", updated.Name)
		require.Equal(t, domain.CatalogueStatusInactive, updated.Status)
		require.True(t, updated.UpdatedAt.After(created.UpdatedAt) || updated.UpdatedAt.Equal(created.UpdatedAt))
	})

	t.Run("returns not found without modifying rows for missing, cross-org, or soft-deleted product", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "update-not-found")
		otherOrgID := fixture.SeedOrganization(t, db, "update-other-org")
		principalID := fixture.SeedPrincipal(t, db)

		active := createProduct(t, repo, orgID, principalID, "Keep Name", domain.CatalogueStatusActive)
		deleted := createProduct(t, repo, orgID, principalID, "Deleted Name", domain.CatalogueStatusActive)
		require.NoError(t, repo.SoftDelete(ctx, orgID, deleted.ID))

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: orgID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: active.ID},
			{name: "soft deleted", orgID: orgID, productID: deleted.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Update(ctx, domain.Product{
					ID:             tc.productID,
					OrganizationID: tc.orgID,
					Name:           "Mutated",
					Status:         domain.CatalogueStatusInactive,
				})
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}

		persisted, err := repo.Find(ctx, orgID, active.ID)
		require.NoError(t, err)
		require.Equal(t, "Keep Name", persisted.Name)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "update-errors")
		principalID := fixture.SeedPrincipal(t, db)
		created := createProduct(t, repo, orgID, principalID, "Valid", domain.CatalogueStatusActive)

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name    string
			ctx     context.Context
			product domain.Product
		}{
			{
				name: "invalid status check constraint",
				ctx:  ctx,
				product: domain.Product{
					ID:             created.ID,
					OrganizationID: orgID,
					Name:           "Valid",
					Status:         domain.CatalogueStatus("archived"),
				},
			},
			{
				name: "invalid uuid",
				ctx:  ctx,
				product: domain.Product{
					ID:             "not-a-uuid",
					OrganizationID: orgID,
					Name:           "Valid",
					Status:         domain.CatalogueStatusActive,
				},
			},
			{
				name: "cancelled context",
				ctx:  cancelledCtx,
				product: domain.Product{
					ID:             created.ID,
					OrganizationID: orgID,
					Name:           "Valid",
					Status:         domain.CatalogueStatusActive,
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Update(tc.ctx, tc.product)
				require.ErrorIs(t, err, domain.ErrProductStorageFailed)
			})
		}
	})
}

func TestRepository_SoftDelete(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("soft deletes active product and rejects repeat or cross-org deletes", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "soft-delete-main")
		otherOrgID := fixture.SeedOrganization(t, db, "soft-delete-other")
		principalID := fixture.SeedPrincipal(t, db)
		created := createProduct(t, repo, orgID, principalID, "To Soft Delete", domain.CatalogueStatusActive)

		require.NoError(t, repo.SoftDelete(ctx, orgID, created.ID))

		_, err := repo.Find(ctx, orgID, created.ID)
		require.ErrorIs(t, err, domain.ErrProductNotFound)

		anyProduct, err := repo.FindAny(ctx, orgID, created.ID)
		require.NoError(t, err)
		require.NotNil(t, anyProduct.DeletedAt)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "already soft deleted", orgID: orgID, productID: created.ID},
			{name: "missing id", orgID: orgID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrgID, productID: created.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				err := repo.SoftDelete(ctx, tc.orgID, tc.productID)
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("rolls back soft delete on transaction failure", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "soft-delete-tx")
		principalID := fixture.SeedPrincipal(t, db)
		created := createProduct(t, repo, orgID, principalID, "Tx Soft Delete", domain.CatalogueStatusActive)
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.SoftDelete(txCtx, orgID, created.ID))
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)

		found, err := repo.Find(ctx, orgID, created.ID)
		require.NoError(t, err)
		require.Nil(t, found.DeletedAt)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "soft-delete-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		require.ErrorIs(t, repo.SoftDelete(ctx, orgID, "not-a-uuid"), domain.ErrProductStorageFailed)
		require.ErrorIs(t, repo.SoftDelete(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099"), domain.ErrProductStorageFailed)
	})
}

func TestRepository_PermanentDelete(t *testing.T) {
	db := testutil.NewTestDB(t)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("requires soft delete and cascades to child variants", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "perm-delete-main")
		otherOrgID := fixture.SeedOrganization(t, db, "perm-delete-other")
		principalID := fixture.SeedPrincipal(t, db)
		created := createProduct(t, repo, orgID, principalID, "Cascade Product", domain.CatalogueStatusActive)

		_, err := db.Exec(`
			INSERT INTO product_variants (organization_id, product_id, name, price, currency, stock, sku, status, created_by)
			VALUES ($1, $2, 'Default', 1000, 'IDR', 1, 'cascade-sku', 'active', $3)
		`, orgID, created.ID, principalID)
		require.NoError(t, err)

		// Active product cannot be permanently deleted.
		require.ErrorIs(t, repo.PermanentDelete(ctx, orgID, created.ID), domain.ErrProductNotFound)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))

		require.NoError(t, repo.SoftDelete(ctx, orgID, created.ID))

		// Wrong organization and missing ID return not found without deleting.
		require.ErrorIs(t, repo.PermanentDelete(ctx, otherOrgID, created.ID), domain.ErrProductNotFound)
		require.ErrorIs(t, repo.PermanentDelete(ctx, orgID, "00000000-0000-0000-0000-000000000099"), domain.ErrProductNotFound)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))

		require.NoError(t, repo.PermanentDelete(ctx, orgID, created.ID))
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE product_id = $1`, created.ID))
	})

	t.Run("rolls back permanent delete on transaction failure", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "perm-delete-tx")
		principalID := fixture.SeedPrincipal(t, db)
		created := createProduct(t, repo, orgID, principalID, "Tx Perm Delete", domain.CatalogueStatusActive)
		require.NoError(t, repo.SoftDelete(ctx, orgID, created.ID))

		rollbackErr := errors.New("rollback")
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.PermanentDelete(txCtx, orgID, created.ID))
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		orgID := fixture.SeedOrganization(t, db, "perm-delete-errors")
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		require.ErrorIs(t, repo.PermanentDelete(ctx, orgID, "not-a-uuid"), domain.ErrProductStorageFailed)
		require.ErrorIs(t, repo.PermanentDelete(cancelledCtx, orgID, "00000000-0000-0000-0000-000000000099"), domain.ErrProductStorageFailed)
	})
}

func createProduct(t *testing.T, repo interface {
	Create(context.Context, domain.Product) (domain.Product, error)
}, orgID, principalID, name string, status domain.CatalogueStatus) domain.Product {
	t.Helper()

	created, err := repo.Create(context.Background(), domain.Product{
		OrganizationID: orgID,
		Name:           name,
		Status:         status,
		CreatedBy:      principalID,
	})
	require.NoError(t, err)
	return created
}
