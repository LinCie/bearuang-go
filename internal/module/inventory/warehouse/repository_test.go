//go:build integration

package warehouse_test

import (
	"context"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/inventory/warehouse"
	"bearuang/internal/pagination"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestRepository_CreateAndListOrganizationScoped(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	fixtures := fixture.NewDatabase(db)
	repo := warehouse.NewRepository(db)
	ctx := context.Background()
	org := fixtures.NewOrganization(t)
	otherOrg := fixtures.NewOrganization(t)

	alpha, err := repo.Create(ctx, domain.Warehouse{OrganizationID: org.ID, Name: "Alpha Hub"})
	require.NoError(t, err)
	require.NotEmpty(t, alpha.ID)
	require.False(t, alpha.CreatedAt.IsZero())
	require.False(t, alpha.UpdatedAt.IsZero())
	require.Nil(t, alpha.DeletedAt)

	beta, err := repo.Create(ctx, domain.Warehouse{OrganizationID: org.ID, Name: "Beta Depot"})
	require.NoError(t, err)

	_, err = repo.Create(ctx, domain.Warehouse{OrganizationID: otherOrg.ID, Name: "Alpha Hub"})
	require.NoError(t, err)

	t.Run("lists only the selected organization's warehouses ordered by name", func(t *testing.T) {
		// When
		got, err := repo.List(ctx, org.ID, pagination.Params{Limit: 10, Offset: 0})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(2), got.Total)
		require.Equal(t, []domain.Warehouse{alpha, beta}, got.Data)
	})

	t.Run("filters warehouses by search term and applies limit and offset", func(t *testing.T) {
		// When
		got, err := repo.List(ctx, org.ID, pagination.Params{Limit: 1, Offset: 0, Search: "depot"})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(1), got.Total)
		require.Equal(t, []domain.Warehouse{beta}, got.Data)
	})

	t.Run("returns empty non-nil slice when no warehouses match", func(t *testing.T) {
		// When
		got, err := repo.List(ctx, org.ID, pagination.Params{Limit: 10, Offset: 0, Search: "nonexistent"})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(0), got.Total)
		require.NotNil(t, got.Data)
		require.Empty(t, got.Data)
	})

	t.Run("finds a warehouse within the selected organization", func(t *testing.T) {
		// When
		got, err := repo.Find(ctx, org.ID, alpha.ID)

		// Then
		require.NoError(t, err)
		require.Equal(t, alpha, got)
	})

	t.Run("returns not found for a warehouse in another organization", func(t *testing.T) {
		// When
		_, err := repo.Find(ctx, otherOrg.ID, alpha.ID)

		// Then
		require.ErrorIs(t, err, domain.ErrWarehouseNotFound)
	})
}

func TestRepository_UpdateAndSoftDeleteLifecycle(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	fixtures := fixture.NewDatabase(db)
	repo := warehouse.NewRepository(db)
	ctx := context.Background()
	org := fixtures.NewOrganization(t)
	otherOrg := fixtures.NewOrganization(t)

	created, err := repo.Create(ctx, domain.Warehouse{OrganizationID: org.ID, Name: "Main Hub"})
	require.NoError(t, err)

	t.Run("updates name within the organization", func(t *testing.T) {
		// When
		updated, err := repo.Update(ctx, domain.Warehouse{
			ID:             created.ID,
			OrganizationID: org.ID,
			Name:           "Main Hub Renamed",
		})

		// Then
		require.NoError(t, err)
		require.Equal(t, "Main Hub Renamed", updated.Name)
		require.False(t, updated.UpdatedAt.Before(created.UpdatedAt))
	})

	t.Run("rejects blank name on create", func(t *testing.T) {
		// When
		_, err := repo.Create(ctx, domain.Warehouse{OrganizationID: org.ID, Name: "   "})

		// Then
		require.Error(t, err)
	})

	t.Run("rejects malformed UUID", func(t *testing.T) {
		// When
		_, err := repo.Find(ctx, org.ID, "not-a-uuid")

		// Then
		require.ErrorIs(t, err, domain.ErrWarehouseInvalidID)
	})

	t.Run("returns not found when updating another organization's warehouse", func(t *testing.T) {
		// When
		_, err := repo.Update(ctx, domain.Warehouse{
			ID:             created.ID,
			OrganizationID: otherOrg.ID,
			Name:           "Hijacked",
		})

		// Then
		require.ErrorIs(t, err, domain.ErrWarehouseNotFound)
	})

	t.Run("soft deletes and hides warehouse from List and Find while keeping FindAny", func(t *testing.T) {
		// When
		err := repo.SoftDelete(ctx, org.ID, created.ID)
		require.NoError(t, err)

		// Then
		_, findErr := repo.Find(ctx, org.ID, created.ID)
		require.ErrorIs(t, findErr, domain.ErrWarehouseNotFound)

		list, listErr := repo.List(ctx, org.ID, pagination.Params{Limit: 10, Offset: 0})
		require.NoError(t, listErr)
		require.Equal(t, int64(0), list.Total)
		require.Empty(t, list.Data)

		anyFound, anyErr := repo.FindAny(ctx, org.ID, created.ID)
		require.NoError(t, anyErr)
		require.NotNil(t, anyFound.DeletedAt)
	})

	t.Run("permanently deletes a soft-deleted warehouse", func(t *testing.T) {
		// When
		err := repo.PermanentDelete(ctx, org.ID, created.ID)
		require.NoError(t, err)

		// Then
		_, findErr := repo.FindAny(ctx, org.ID, created.ID)
		require.ErrorIs(t, findErr, domain.ErrWarehouseNotFound)
	})
}
