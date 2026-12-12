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
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("inserts active and inactive products", func(t *testing.T) {
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		for _, tc := range []struct {
			name   string
			status domain.CatalogueStatus
		}{
			{name: "Espresso", status: domain.CatalogueStatusActive},
			{name: "Seasonal Blend", status: domain.CatalogueStatusInactive},
		} {
			t.Run(string(tc.status), func(t *testing.T) {
				created, err := repo.Create(ctx, domain.Product{OrganizationID: org.ID, CreatedBy: principal.ID, Name: tc.name, Status: tc.status})
				require.NoError(t, err)
				require.NotEmpty(t, created.ID)
				require.Equal(t, org.ID, created.OrganizationID)
				require.Equal(t, tc.name, created.Name)
				require.Equal(t, tc.status, created.Status)
				require.Equal(t, principal.ID, created.CreatedBy)
				require.False(t, created.CreatedAt.IsZero())
				require.False(t, created.UpdatedAt.IsZero())
				require.Nil(t, created.DeletedAt)
			})
		}
	})

	t.Run("participates in transaction rollback", func(t *testing.T) {
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			created, err := repo.Create(txCtx, domain.Product{OrganizationID: org.ID, CreatedBy: principal.ID, Name: "Rolled Back", Status: domain.CatalogueStatusActive})
			require.NoError(t, err)
			require.NotEmpty(t, created.ID)
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE organization_id = $1`, org.ID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name    string
			ctx     context.Context
			product domain.Product
		}{
			{
				name:    "invalid status check constraint",
				ctx:     ctx,
				product: domain.Product{OrganizationID: org.ID, CreatedBy: principal.ID, Name: "Bad Status", Status: domain.CatalogueStatus("archived")},
			},
			{
				name:    "missing organization foreign key",
				ctx:     ctx,
				product: domain.Product{OrganizationID: "00000000-0000-0000-0000-000000000099", CreatedBy: principal.ID, Name: "Missing Org", Status: domain.CatalogueStatusActive},
			},
			{
				name:    "missing principal foreign key",
				ctx:     ctx,
				product: domain.Product{OrganizationID: org.ID, CreatedBy: "00000000-0000-0000-0000-000000000099", Name: "Missing Principal", Status: domain.CatalogueStatusActive},
			},
			{
				name:    "invalid organization uuid",
				ctx:     ctx,
				product: domain.Product{OrganizationID: "not-a-uuid", CreatedBy: principal.ID, Name: "Bad UUID", Status: domain.CatalogueStatusActive},
			},
			{
				name:    "cancelled context",
				ctx:     cancelledCtx,
				product: domain.Product{OrganizationID: org.ID, CreatedBy: principal.ID, Name: "Cancelled", Status: domain.CatalogueStatusActive},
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
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("returns empty non-nil slice when organization has no products", func(t *testing.T) {
		org := f.NewOrganization(t)
		got, err := repo.List(ctx, org.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Empty(t, got)
	})

	t.Run("lists active products in creation order scoped to organization", func(t *testing.T) {
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		first := f.NewProduct(t, org, principal)
		second := f.NewProduct(t, org, principal)
		_, err := db.Exec(`UPDATE products SET status = 'inactive' WHERE id = $1`, second.ID)
		require.NoError(t, err)
		deleted := f.NewProduct(t, org, principal)
		f.NewProduct(t, otherOrg, principal)

		require.NoError(t, repo.SoftDelete(ctx, org.ID, deleted.ID))

		got, err := repo.List(ctx, org.ID)
		require.NoError(t, err)
		require.Len(t, got, 2)
		require.Equal(t, []string{first.ID, second.ID}, []string{got[0].ID, got[1].ID})
	})

	t.Run("maps storage failures", func(t *testing.T) {
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name  string
			ctx   context.Context
			orgID string
		}{
			{name: "invalid uuid", ctx: ctx, orgID: "not-a-uuid"},
			{name: "cancelled context", ctx: cancelledCtx, orgID: org.ID},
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
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("finds active product and respects scoping and soft delete", func(t *testing.T) {
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		active := f.NewProduct(t, org, principal)
		deleted := f.NewProduct(t, org, principal)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, deleted.ID))

		got, err := repo.Find(ctx, org.ID, active.ID)
		require.NoError(t, err)
		require.Equal(t, active.ID, got.ID)
		require.Equal(t, active.Name, got.Name)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: active.ID},
			{name: "soft deleted", orgID: org.ID, productID: deleted.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.Find(ctx, tc.orgID, tc.productID)
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("reads uncommitted product inside transaction", func(t *testing.T) {
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			created, err := repo.Create(txCtx, domain.Product{OrganizationID: org.ID, CreatedBy: principal.ID, Name: "In Tx", Status: domain.CatalogueStatusActive})
			require.NoError(t, err)

			got, err := repo.Find(txCtx, org.ID, created.ID)
			require.NoError(t, err)
			require.Equal(t, created.ID, got.ID)

			_, outsideErr := repo.Find(ctx, org.ID, created.ID)
			require.ErrorIs(t, outsideErr, domain.ErrProductNotFound)
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		for _, tc := range []struct {
			name      string
			ctx       context.Context
			orgID     string
			productID string
		}{
			{name: "invalid uuid", ctx: ctx, orgID: org.ID, productID: "not-a-uuid"},
			{name: "cancelled context", ctx: cancelledCtx, orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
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
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("finds active and soft-deleted products within organization", func(t *testing.T) {
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		active := f.NewProduct(t, org, principal)
		deleted := f.NewProduct(t, org, principal)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, deleted.ID))

		gotActive, err := repo.FindAny(ctx, org.ID, active.ID)
		require.NoError(t, err)
		require.Nil(t, gotActive.DeletedAt)

		gotDeleted, err := repo.FindAny(ctx, org.ID, deleted.ID)
		require.NoError(t, err)
		require.NotNil(t, gotDeleted.DeletedAt)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: deleted.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := repo.FindAny(ctx, tc.orgID, tc.productID)
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("maps storage failures", func(t *testing.T) {
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		_, err := repo.FindAny(ctx, org.ID, "not-a-uuid")
		require.ErrorIs(t, err, domain.ErrProductStorageFailed)

		_, err = repo.FindAny(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099")
		require.ErrorIs(t, err, domain.ErrProductStorageFailed)
	})
}

func TestRepository_Update(t *testing.T) {
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("updates name, status, and updated_at", func(t *testing.T) {
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)

		time.Sleep(5 * time.Millisecond)
		updated, err := repo.Update(ctx, domain.Product{
			ID:             created.ID,
			OrganizationID: org.ID,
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
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		active := f.NewProduct(t, org, principal)
		deleted := f.NewProduct(t, org, principal)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, deleted.ID))

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: active.ID},
			{name: "soft deleted", orgID: org.ID, productID: deleted.ID},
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

		persisted, err := repo.Find(ctx, org.ID, active.ID)
		require.NoError(t, err)
		require.Equal(t, active.Name, persisted.Name)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)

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
					OrganizationID: org.ID,
					Name:           "Valid",
					Status:         domain.CatalogueStatus("archived"),
				},
			},
			{
				name: "invalid uuid",
				ctx:  ctx,
				product: domain.Product{
					ID:             "not-a-uuid",
					OrganizationID: org.ID,
					Name:           "Valid",
					Status:         domain.CatalogueStatusActive,
				},
			},
			{
				name: "cancelled context",
				ctx:  cancelledCtx,
				product: domain.Product{
					ID:             created.ID,
					OrganizationID: org.ID,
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
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("soft deletes active product and rejects repeat or cross-org deletes", func(t *testing.T) {
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)

		require.NoError(t, repo.SoftDelete(ctx, org.ID, created.ID))

		_, err := repo.Find(ctx, org.ID, created.ID)
		require.ErrorIs(t, err, domain.ErrProductNotFound)

		anyProduct, err := repo.FindAny(ctx, org.ID, created.ID)
		require.NoError(t, err)
		require.NotNil(t, anyProduct.DeletedAt)

		for _, tc := range []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "already soft deleted", orgID: org.ID, productID: created.ID},
			{name: "missing id", orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: created.ID},
		} {
			t.Run(tc.name, func(t *testing.T) {
				err := repo.SoftDelete(ctx, tc.orgID, tc.productID)
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("rolls back soft delete on transaction failure", func(t *testing.T) {
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)
		rollbackErr := errors.New("rollback")

		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.SoftDelete(txCtx, org.ID, created.ID))
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)

		found, err := repo.Find(ctx, org.ID, created.ID)
		require.NoError(t, err)
		require.Nil(t, found.DeletedAt)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		require.ErrorIs(t, repo.SoftDelete(ctx, org.ID, "not-a-uuid"), domain.ErrProductStorageFailed)
		require.ErrorIs(t, repo.SoftDelete(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099"), domain.ErrProductStorageFailed)
	})
}

func TestRepository_PermanentDelete(t *testing.T) {
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("requires soft delete and cascades to child variants", func(t *testing.T) {
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)

		f.NewProductVariant(t, created)

		// Active product cannot be permanently deleted.
		require.ErrorIs(t, repo.PermanentDelete(ctx, org.ID, created.ID), domain.ErrProductNotFound)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))

		require.NoError(t, repo.SoftDelete(ctx, org.ID, created.ID))

		// Wrong organization and missing ID return not found without deleting.
		require.ErrorIs(t, repo.PermanentDelete(ctx, otherOrg.ID, created.ID), domain.ErrProductNotFound)
		require.ErrorIs(t, repo.PermanentDelete(ctx, org.ID, "00000000-0000-0000-0000-000000000099"), domain.ErrProductNotFound)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))

		require.NoError(t, repo.PermanentDelete(ctx, org.ID, created.ID))
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE product_id = $1`, created.ID))
	})

	t.Run("rolls back permanent delete on transaction failure", func(t *testing.T) {
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, created.ID))

		rollbackErr := errors.New("rollback")
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.PermanentDelete(txCtx, org.ID, created.ID))
			return rollbackErr
		})
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		require.ErrorIs(t, repo.PermanentDelete(ctx, org.ID, "not-a-uuid"), domain.ErrProductStorageFailed)
		require.ErrorIs(t, repo.PermanentDelete(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099"), domain.ErrProductStorageFailed)
	})
}
