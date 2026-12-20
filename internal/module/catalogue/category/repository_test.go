//go:build integration

package category_test

import (
	"context"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/category"
	"bearuang/internal/pagination"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestRepository_CreateAndListOrganizationHierarchy(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	fixtures := fixture.NewDatabase(db)
	repo := category.NewRepository(db)
	ctx := context.Background()
	organization := fixtures.NewOrganization(t)
	otherOrganization := fixtures.NewOrganization(t)

	root, err := repo.Create(ctx, domain.Category{
		OrganizationID: organization.ID,
		Name:           "Beverages",
	})
	require.NoError(t, err)

	parentID := root.ID
	child, err := repo.Create(ctx, domain.Category{
		OrganizationID: organization.ID,
		Name:           "Coffee",
		ParentID:       &parentID,
	})
	require.NoError(t, err)

	_, err = repo.Create(ctx, domain.Category{
		OrganizationID: otherOrganization.ID,
		Name:           "Beverages",
	})
	require.NoError(t, err)

	t.Run("lists only the selected organization's categories ordered by name", func(t *testing.T) {
		// When
		got, err := repo.List(ctx, organization.ID, pagination.Params{Limit: 10, Offset: 0})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(2), got.Total)
		require.Equal(t, []domain.Category{root, child}, got.Data)
	})

	t.Run("applies limit and offset while returning full total", func(t *testing.T) {
		// When
		got, err := repo.List(ctx, organization.ID, pagination.Params{Limit: 1, Offset: 1})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(2), got.Total)
		require.Equal(t, []domain.Category{child}, got.Data)
	})

	t.Run("filters categories by search term case-insensitively", func(t *testing.T) {
		// When
		got, err := repo.List(ctx, organization.ID, pagination.Params{Limit: 10, Offset: 0, Search: "off"})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(1), got.Total)
		require.Equal(t, []domain.Category{child}, got.Data)
	})

	t.Run("returns empty non-nil slice when no categories match", func(t *testing.T) {
		// When
		got, err := repo.List(ctx, organization.ID, pagination.Params{Limit: 10, Offset: 0, Search: "nonexistent"})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(0), got.Total)
		require.NotNil(t, got.Data)
		require.Empty(t, got.Data)
	})

	t.Run("returns empty non-nil slice with total when offset is past the end", func(t *testing.T) {
		// When
		got, err := repo.List(ctx, organization.ID, pagination.Params{Limit: 10, Offset: 5})

		// Then
		require.NoError(t, err)
		require.Equal(t, int64(2), got.Total)
		require.NotNil(t, got.Data)
		require.Empty(t, got.Data)
	})

	t.Run("finds a category within the selected organization", func(t *testing.T) {
		// When
		got, err := repo.Find(ctx, organization.ID, child.ID)

		// Then
		require.NoError(t, err)
		require.Equal(t, child, got)
	})

	t.Run("returns not found for a missing category", func(t *testing.T) {
		// When
		_, err := repo.Find(ctx, organization.ID, "00000000-0000-0000-0000-000000000000")

		// Then
		require.ErrorIs(t, err, domain.ErrCategoryNotFound)
	})
}

func TestRepository_RejectsCrossOrganizationParent(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	fixtures := fixture.NewDatabase(db)
	repo := category.NewRepository(db)
	ctx := context.Background()
	parentOrganization := fixtures.NewOrganization(t)
	childOrganization := fixtures.NewOrganization(t)

	parent, err := repo.Create(ctx, domain.Category{
		OrganizationID: parentOrganization.ID,
		Name:           "Beverages",
	})
	require.NoError(t, err)

	// When
	_, err = repo.Create(ctx, domain.Category{
		OrganizationID: childOrganization.ID,
		Name:           "Coffee",
		ParentID:       &parent.ID,
	})

	// Then
	require.ErrorIs(t, err, domain.ErrCategoryNotFound)
}

func TestRepository_DeleteRequiresEmptyCategory(t *testing.T) {
	// Given
	db := testutil.NewTestDB(t)
	fixtures := fixture.NewDatabase(db)
	repo := category.NewRepository(db)
	ctx := context.Background()
	organization := fixtures.NewOrganization(t)

	root, err := repo.Create(ctx, domain.Category{
		OrganizationID: organization.ID,
		Name:           "Beverages",
	})
	require.NoError(t, err)

	parentID := root.ID
	fixtures.NewCategory(t, organization, "Coffee", &parentID)

	// When
	err = repo.Delete(ctx, organization.ID, root.ID)

	// Then
	require.ErrorIs(t, err, domain.ErrCategoryNotEmpty)
}
