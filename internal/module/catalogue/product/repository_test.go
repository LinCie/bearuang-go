//go:build integration

package product_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/product"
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
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("inserts active and inactive products", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		tests := []struct {
			name        string
			description string
			status      domain.CatalogueStatus
		}{
			{name: "Espresso", description: "A concentrated coffee", status: domain.CatalogueStatusActive},
			{name: "Seasonal Blend", description: "A rotating blend", status: domain.CatalogueStatusInactive},
		}

		for _, tc := range tests {
			t.Run(string(tc.status), func(t *testing.T) {
				// When
				created, err := repo.Create(ctx, domain.Product{OrganizationID: org.ID, CreatedBy: principal.ID, Name: tc.name, Description: tc.description, Status: tc.status})

				// Then
				require.NoError(t, err)
				require.NotEmpty(t, created.ID)
				require.Equal(t, org.ID, created.OrganizationID)
				require.Equal(t, tc.name, created.Name)
				require.Equal(t, tc.description, created.Description)
				require.Equal(t, tc.status, created.Status)
				require.Equal(t, principal.ID, created.CreatedBy)
				require.False(t, created.CreatedAt.IsZero())
				require.False(t, created.UpdatedAt.IsZero())
				require.Nil(t, created.DeletedAt)
			})
		}
	})

	t.Run("participates in transaction rollback", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		rollbackErr := errors.New("rollback")

		// When
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			created, err := repo.Create(txCtx, domain.Product{OrganizationID: org.ID, CreatedBy: principal.ID, Name: "Rolled Back", Status: domain.CatalogueStatusActive})
			require.NoError(t, err)
			require.NotEmpty(t, created.ID)
			return rollbackErr
		})

		// Then
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE organization_id = $1`, org.ID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		tests := []struct {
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
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Create(tc.ctx, tc.product)

				// Then
				require.ErrorIs(t, err, domain.ErrProductStorageFailed)
			})
		}
	})
}

func TestRepository_List(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("maps select failure after successful count", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		f.NewProduct(t, org, f.NewPrincipal(t))
		// PostgreSQL rejects a negative OFFSET on the data query only.

		// When
		_, err := repo.List(ctx, org.ID, product.ListParams{Params: pagination.Params{Limit: 1, Offset: -1}})

		// Then
		require.ErrorIs(t, err, domain.ErrProductStorageFailed)
	})

	t.Run("returns empty non-nil slice when organization has no products", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)

		// When
		got, err := repo.List(ctx, org.ID, product.ListParams{Params: pagination.Params{Limit: 20}})

		// Then
		require.NoError(t, err)
		require.Equal(t, pagination.Result[domain.Product]{Data: []domain.Product{}}, got)
	})

	t.Run("lists active products in creation order scoped to organization", func(t *testing.T) {
		// Given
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

		// When
		got, err := repo.List(ctx, org.ID, product.ListParams{Params: pagination.Params{Limit: 20}})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(2), got.Total)
		require.Len(t, got.Data, 2)
		require.Equal(t, []string{first.ID, second.ID}, []string{got.Data[0].ID, got.Data[1].ID})
	})

	t.Run("pages in creation order with id breaking ties", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		ids := make([]string, 101)
		for i := range ids {
			ids[i] = f.NewProduct(t, org, principal).ID
		}
		slices.Sort(ids)
		_, err := db.Exec(`UPDATE products SET created_at = CASE WHEN id = $1 THEN now() ELSE now() - interval '1 day' END WHERE organization_id = $2`, ids[0], org.ID)
		require.NoError(t, err)
		ids = append(ids[1:], ids[0])

		tests := []struct {
			name          string
			limit, offset int
			want          []string
		}{
			{"first", 2, 0, ids[:2]}, {"next", 2, 2, ids[2:4]},
			{"single", 1, 1, ids[1:2]}, {"maximum", 100, 0, ids[:100]},
			{"partial", 2, 100, ids[100:]}, {"end", 2, 101, []string{}}, {"past end", 2, 102, []string{}},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				got, err := repo.List(ctx, org.ID, product.ListParams{Params: pagination.Params{Limit: tc.limit, Offset: tc.offset}})

				// Then
				require.NoError(t, err)
				require.Equal(t, int64(101), got.Total)
				require.NotNil(t, got.Data)
				actual := make([]string, len(got.Data))
				for i, p := range got.Data {
					actual[i] = p.ID
				}
				require.Equal(t, tc.want, actual)
			})
		}
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		tests := []struct {
			name  string
			ctx   context.Context
			orgID string
		}{
			{name: "invalid uuid", ctx: ctx, orgID: "not-a-uuid"},
			{name: "cancelled context", ctx: cancelledCtx, orgID: org.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.List(tc.ctx, tc.orgID, product.ListParams{Params: pagination.Params{Limit: 20}})

				// Then
				require.ErrorIs(t, err, domain.ErrProductStorageFailed)
			})
		}
	})
}

func TestRepository_ListCategory(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	ctx := context.Background()
	org := f.NewOrganization(t)
	principal := f.NewPrincipal(t)
	root := f.NewCategory(t, org, "Electronics", nil)
	child := f.NewCategory(t, org, "Computers", &root.ID)
	leaf := f.NewCategory(t, org, "Laptops", &child.ID)
	sibling := f.NewCategory(t, org, "Phones", &root.ID)
	other := f.NewCategory(t, org, "Furniture", nil)
	foreign := f.NewCategory(t, f.NewOrganization(t), "Foreign", nil)
	add := func(category domain.Category) string {
		t.Helper()
		p := f.NewProduct(t, org, principal)
		f.AssignProductCategory(t, p, category)
		return p.ID
	}
	a, b, c, d, e := add(root), add(child), add(leaf), add(sibling), add(other)
	uncategorized := f.NewProduct(t, org, principal)
	require.NoError(t, repo.SoftDelete(ctx, org.ID, add(leaf)))
	_, err := db.Exec(`UPDATE products SET name = 'Laptop' WHERE id IN ($1, $2)`, c, e)
	require.NoError(t, err)

	tests := []struct {
		name, categoryID, search string
		limit, offset            int
		want                     []string
		total                    int64
	}{
		{"unfiltered", "", "", 20, 0, []string{a, b, c, d, e, uncategorized.ID}, 6},
		{"root and all descendants", root.ID, "", 20, 0, []string{a, b, c, d}, 4},
		{"exclude ancestors and siblings", child.ID, "", 20, 0, []string{b, c}, 2},
		{"leaf excludes deleted", leaf.ID, "", 20, 0, []string{c}, 1},
		{"search within subtree", root.ID, "laptop", 20, 0, []string{c}, 1},
		{"filtered page", child.ID, "", 1, 1, []string{c}, 2},
		{"foreign", foreign.ID, "", 20, 0, nil, 0},
		{"unknown", "01912345-1234-7123-8123-123456789abc", "", 20, 0, nil, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			params := product.ListParams{Params: pagination.Params{Limit: tc.limit, Offset: tc.offset, Search: tc.search}, CategoryID: tc.categoryID}

			// When
			got, err := repo.List(ctx, org.ID, params)

			// Then
			require.NoError(t, err)
			require.Equal(t, tc.total, got.Total)
			var ids []string
			for _, p := range got.Data {
				ids = append(ids, p.ID)
			}
			require.Equal(t, tc.want, ids)
		})
	}
}

func TestRepository_ListSearch(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	ctx := context.Background()
	org := f.NewOrganization(t)
	otherOrg := f.NewOrganization(t)
	principal := f.NewPrincipal(t)

	byName := f.NewProduct(t, org, principal)
	byDescription := f.NewProduct(t, org, principal)
	foreign := f.NewProduct(t, otherOrg, principal)
	deleted := f.NewProduct(t, org, principal)

	productsToSeed := []struct {
		product     domain.Product
		name        string
		description string
	}{
		{byName, "Vanilla Latte", "Sweet and creamy"},
		{byDescription, "Cold Brew", "Cacao with oat milk"},
		{foreign, "Vanilla Latte", "Foreign product"},
		{deleted, "Vanilla Latte", "Deleted product"},
	}

	for _, tc := range productsToSeed {
		_, err := db.Exec(`UPDATE products SET name = $2, description = $3 WHERE id = $1`, tc.product.ID, tc.name, tc.description)
		require.NoError(t, err)
	}
	require.NoError(t, repo.SoftDelete(ctx, org.ID, deleted.ID))

	tests := []struct {
		name      string
		search    string
		wantID    string
		wantTotal int64
	}{
		{name: "case insensitive partial name match", search: "LATTE", wantID: byName.ID, wantTotal: 1},
		{name: "description match", search: "cacao", wantID: byDescription.ID, wantTotal: 1},
		{name: "no matches", search: "not-found", wantTotal: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// When
			got, err := repo.List(ctx, org.ID, product.ListParams{Params: pagination.Params{Limit: 1, Search: tc.search}})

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

func TestRepository_Find(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("finds active product and respects scoping and soft delete", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		active := f.NewProduct(t, org, principal)
		deleted := f.NewProduct(t, org, principal)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, deleted.ID))

		// When
		got, err := repo.Find(ctx, org.ID, active.ID)

		// Then
		require.NoError(t, err)
		require.Equal(t, active.ID, got.ID)
		require.Equal(t, active.Name, got.Name)

		tests := []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: active.ID},
			{name: "soft deleted", orgID: org.ID, productID: deleted.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Find(ctx, tc.orgID, tc.productID)

				// Then
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("reads uncommitted product inside transaction", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		rollbackErr := errors.New("rollback")

		// When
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

		// Then
		require.ErrorIs(t, err, rollbackErr)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		tests := []struct {
			name      string
			ctx       context.Context
			orgID     string
			productID string
		}{
			{name: "invalid uuid", ctx: ctx, orgID: org.ID, productID: "not-a-uuid"},
			{name: "cancelled context", ctx: cancelledCtx, orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Find(tc.ctx, tc.orgID, tc.productID)

				// Then
				require.ErrorIs(t, err, domain.ErrProductStorageFailed)
			})
		}
	})
}

func TestRepository_FindAny(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("finds active and soft-deleted products within organization", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		active := f.NewProduct(t, org, principal)
		deleted := f.NewProduct(t, org, principal)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, deleted.ID))

		// When
		gotActive, err := repo.FindAny(ctx, org.ID, active.ID)

		// Then
		require.NoError(t, err)
		require.Nil(t, gotActive.DeletedAt)

		// When
		gotDeleted, err := repo.FindAny(ctx, org.ID, deleted.ID)

		// Then
		require.NoError(t, err)
		require.NotNil(t, gotDeleted.DeletedAt)

		tests := []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: deleted.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.FindAny(ctx, tc.orgID, tc.productID)

				// Then
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		_, err := repo.FindAny(ctx, org.ID, "not-a-uuid")

		// Then
		require.ErrorIs(t, err, domain.ErrProductStorageFailed)

		// When
		_, err = repo.FindAny(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, err, domain.ErrProductStorageFailed)
	})
}

func TestRepository_Update(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	ctx := context.Background()

	t.Run("updates name, status, and updated_at", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)

		time.Sleep(5 * time.Millisecond)

		// When
		updated, err := repo.Update(ctx, domain.Product{
			ID:             created.ID,
			OrganizationID: org.ID,
			Name:           "New Name",
			Description:    "New product details",
			Status:         domain.CatalogueStatusInactive,
		})

		// Then
		require.NoError(t, err)
		require.Equal(t, created.ID, updated.ID)
		require.Equal(t, "New Name", updated.Name)
		require.Equal(t, "New product details", updated.Description)
		require.Equal(t, domain.CatalogueStatusInactive, updated.Status)
		require.True(t, updated.UpdatedAt.After(created.UpdatedAt) || updated.UpdatedAt.Equal(created.UpdatedAt))
	})

	t.Run("returns not found without modifying rows for missing, cross-org, or soft-deleted product", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)

		active := f.NewProduct(t, org, principal)
		deleted := f.NewProduct(t, org, principal)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, deleted.ID))

		tests := []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "missing id", orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: active.ID},
			{name: "soft deleted", orgID: org.ID, productID: deleted.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Update(ctx, domain.Product{
					ID:             tc.productID,
					OrganizationID: tc.orgID,
					Name:           "Mutated",
					Status:         domain.CatalogueStatusInactive,
				})

				// Then
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}

		persisted, err := repo.Find(ctx, org.ID, active.ID)
		require.NoError(t, err)
		require.Equal(t, active.Name, persisted.Name)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)

		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		tests := []struct {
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
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				_, err := repo.Update(tc.ctx, tc.product)

				// Then
				require.ErrorIs(t, err, domain.ErrProductStorageFailed)
			})
		}
	})
}

func TestRepository_SoftDelete(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("soft deletes active product and rejects repeat or cross-org deletes", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)

		// When
		deleteErr := repo.SoftDelete(ctx, org.ID, created.ID)

		// Then
		require.NoError(t, deleteErr)

		_, err := repo.Find(ctx, org.ID, created.ID)
		require.ErrorIs(t, err, domain.ErrProductNotFound)

		anyProduct, err := repo.FindAny(ctx, org.ID, created.ID)
		require.NoError(t, err)
		require.NotNil(t, anyProduct.DeletedAt)

		tests := []struct {
			name      string
			orgID     string
			productID string
		}{
			{name: "already soft deleted", orgID: org.ID, productID: created.ID},
			{name: "missing id", orgID: org.ID, productID: "00000000-0000-0000-0000-000000000099"},
			{name: "wrong organization", orgID: otherOrg.ID, productID: created.ID},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				// When
				err := repo.SoftDelete(ctx, tc.orgID, tc.productID)

				// Then
				require.ErrorIs(t, err, domain.ErrProductNotFound)
			})
		}
	})

	t.Run("rolls back soft delete on transaction failure", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)
		rollbackErr := errors.New("rollback")

		// When
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.SoftDelete(txCtx, org.ID, created.ID))
			return rollbackErr
		})

		// Then
		require.ErrorIs(t, err, rollbackErr)

		found, err := repo.Find(ctx, org.ID, created.ID)
		require.NoError(t, err)
		require.Nil(t, found.DeletedAt)
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		deleteErr := repo.SoftDelete(ctx, org.ID, "not-a-uuid")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductStorageFailed)

		// When
		deleteErr = repo.SoftDelete(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductStorageFailed)
	})
}

func TestRepository_PermanentDelete(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	repo := product.NewRepository(db)
	txManager := database.NewTransactionManager(db)
	ctx := context.Background()

	t.Run("requires soft delete and cascades to child variants", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		otherOrg := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)

		f.NewProductVariant(t, created)

		// Active product cannot be permanently deleted.

		// When
		deleteErr := repo.PermanentDelete(ctx, org.ID, created.ID)

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductNotFound)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))

		require.NoError(t, repo.SoftDelete(ctx, org.ID, created.ID))

		// Wrong organization and missing ID return not found without deleting.

		// When
		deleteErr = repo.PermanentDelete(ctx, otherOrg.ID, created.ID)

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductNotFound)

		// When
		deleteErr = repo.PermanentDelete(ctx, org.ID, "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductNotFound)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))

		// When
		deleteErr = repo.PermanentDelete(ctx, org.ID, created.ID)

		// Then
		require.NoError(t, deleteErr)
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))
		require.Equal(t, 0, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE product_id = $1`, created.ID))
	})

	t.Run("rolls back permanent delete on transaction failure", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		principal := f.NewPrincipal(t)
		created := f.NewProduct(t, org, principal)
		require.NoError(t, repo.SoftDelete(ctx, org.ID, created.ID))

		rollbackErr := errors.New("rollback")

		// When
		err := txManager.InTransaction(ctx, func(txCtx context.Context) error {
			require.NoError(t, repo.PermanentDelete(txCtx, org.ID, created.ID))
			return rollbackErr
		})

		// Then
		require.ErrorIs(t, err, rollbackErr)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM products WHERE id = $1`, created.ID))
	})

	t.Run("maps storage failures", func(t *testing.T) {
		// Given
		org := f.NewOrganization(t)
		cancelledCtx, cancel := context.WithCancel(ctx)
		cancel()

		// When
		deleteErr := repo.PermanentDelete(ctx, org.ID, "not-a-uuid")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductStorageFailed)

		// When
		deleteErr = repo.PermanentDelete(cancelledCtx, org.ID, "00000000-0000-0000-0000-000000000099")

		// Then
		require.ErrorIs(t, deleteErr, domain.ErrProductStorageFailed)
	})
}
