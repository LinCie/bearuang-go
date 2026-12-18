package category_test

import (
	"context"
	"errors"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/category"
	"bearuang/internal/module/catalogue/category/mock"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	input := domain.Category{OrganizationID: "org-1", Name: "Beverages"}
	created := input
	created.ID = "cat-1"

	t.Run("creates and audits a root category in a transaction", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockCategoryRepository(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(
			func(ctx context.Context, fn func(context.Context) error) error {
				return fn(ctx)
			},
		)
		repo.EXPECT().Create(ctx, input).Return(created, nil)
		auditLogs.EXPECT().Record(
			ctx,
			"user-1",
			domain.AuditModuleCatalogueCategory,
			domain.AuditActionCreate,
			"cat-1",
		).Return(domain.AuditLog{}, nil)

		got, err := category.NewService(repo, transactions, auditLogs).Create(ctx, input, "user-1")

		require.NoError(t, err)
		require.Equal(t, created, got)
	})

	t.Run("rejects a blank name without side effects", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockCategoryRepository(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)
		input := domain.Category{OrganizationID: "org-1", Name: "  "}

		_, err := category.NewService(repo, transactions, auditLogs).Create(ctx, input, "user-1")

		require.ErrorIs(t, err, domain.ErrCategoryInvalidInput)
	})

	t.Run("returns audit failure and rolls back the transaction", func(t *testing.T) {
		auditErr := errors.New("audit failed")
		ctrl := gomock.NewController(t)
		repo := mock.NewMockCategoryRepository(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(
			func(ctx context.Context, fn func(context.Context) error) error {
				return fn(ctx)
			},
		)
		repo.EXPECT().Create(ctx, input).Return(created, nil)
		auditLogs.EXPECT().Record(
			ctx,
			"user-1",
			domain.AuditModuleCatalogueCategory,
			domain.AuditActionCreate,
			"cat-1",
		).Return(domain.AuditLog{}, auditErr)

		_, err := category.NewService(repo, transactions, auditLogs).Create(ctx, input, "user-1")

		require.ErrorIs(t, err, auditErr)
	})

	t.Run("returns repository failure without auditing", func(t *testing.T) {
		storageErr := errors.New("storage failed")
		ctrl := gomock.NewController(t)
		repo := mock.NewMockCategoryRepository(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(
			func(ctx context.Context, fn func(context.Context) error) error {
				return fn(ctx)
			},
		)
		repo.EXPECT().Create(ctx, input).Return(domain.Category{}, storageErr)

		_, err := category.NewService(repo, transactions, auditLogs).Create(ctx, input, "user-1")

		require.ErrorIs(t, err, storageErr)
	})
}

func TestService_List(t *testing.T) {
	ctx := context.Background()
	categories := []domain.Category{
		{ID: "cat-1", OrganizationID: "org-1", Name: "Beverages"},
	}

	ctrl := gomock.NewController(t)
	repo := mock.NewMockCategoryRepository(ctrl)
	repo.EXPECT().List(ctx, "org-1").Return(categories, nil)

	got, err := category.NewService(repo, nil, nil).List(ctx, "org-1")

	require.NoError(t, err)
	require.Equal(t, categories, got)
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	found := domain.Category{ID: "cat-1", OrganizationID: "org-1", Name: "Beverages"}

	ctrl := gomock.NewController(t)
	repo := mock.NewMockCategoryRepository(ctrl)
	repo.EXPECT().Find(ctx, "org-1", "cat-1").Return(found, nil)

	got, err := category.NewService(repo, nil, nil).Find(ctx, "org-1", "cat-1")

	require.NoError(t, err)
	require.Equal(t, found, got)
}

func TestService_Delete(t *testing.T) {
	ctx := context.Background()

	ctrl := gomock.NewController(t)
	repo := mock.NewMockCategoryRepository(ctrl)
	transactions := mock.NewMockTransactionManager(ctrl)
	auditLogs := mock.NewMockAuditLogger(ctrl)

	transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		},
	)
	repo.EXPECT().Delete(ctx, "org-1", "cat-1").Return(domain.ErrCategoryNotEmpty)

	err := category.NewService(repo, transactions, auditLogs).Delete(ctx, "org-1", "cat-1", "user-1")

	require.ErrorIs(t, err, domain.ErrCategoryNotEmpty)
}

func TestService_Update(t *testing.T) {
	ctx := context.Background()
	childID := "cat-child"
	categoryToRename := domain.Category{
		ID:             "cat-1",
		OrganizationID: "org-1",
		Name:           "Beverages",
	}
	categoryToMoveUnderDescendant := domain.Category{
		ID:             "cat-parent",
		OrganizationID: "org-1",
		Name:           "Beverages",
		ParentID:       &childID,
	}

	for _, tt := range []struct {
		name             string
		category         domain.Category
		wouldCreateCycle bool
		wantCategory     domain.Category
		wantErr          error
	}{
		{
			name:         "updates a root category and records audit log",
			category:     categoryToRename,
			wantCategory: categoryToRename,
		},
		{
			name:             "rejects moving category under its descendant",
			category:         categoryToMoveUnderDescendant,
			wouldCreateCycle: true,
			wantErr:          domain.ErrCategoryConflict,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockCategoryRepository(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(
				func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				},
			)
			repo.EXPECT().LockHierarchy(ctx, "org-1").Return(nil)

			if tt.category.ParentID != nil {
				repo.EXPECT().WouldCreateCycle(
					ctx,
					"org-1",
					tt.category.ID,
					*tt.category.ParentID,
				).Return(tt.wouldCreateCycle, nil)
			}

			if !tt.wouldCreateCycle {
				repo.EXPECT().Update(ctx, tt.category).Return(tt.wantCategory, nil)
				auditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueCategory,
					domain.AuditActionUpdate,
					tt.category.ID,
				).Return(domain.AuditLog{}, nil)
			}

			got, err := category.NewService(repo, transactions, auditLogs).Update(ctx, tt.category, "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.Category{}, got)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.wantCategory, got)
		})
	}
}
