package category_test

import (
	"context"
	"errors"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/category"
	"bearuang/internal/module/catalogue/category/mock"
	"bearuang/internal/pagination"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	actorID := "user-1"
	createErr := errors.New("create category failed")
	auditErr := errors.New("record audit log failed")

	input := domain.Category{OrganizationID: "org-1", Name: "Beverages"}
	created := input
	created.ID = "cat-1"

	tests := []struct {
		name         string
		input        domain.Category
		setupMock    func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger)
		wantCategory domain.Category
		wantErr      error
	}{
		{
			name:  "creates and audits a root category in a transaction",
			input: input,
			setupMock: func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, input).Return(created, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleCatalogueCategory, domain.AuditActionCreate, created.ID).Return(domain.AuditLog{}, nil)
			},
			wantCategory: created,
			wantErr:      nil,
		},
		{
			name:    "rejects a blank name without side effects",
			input:   domain.Category{OrganizationID: "org-1", Name: "  "},
			wantErr: domain.ErrCategoryInvalidInput,
		},
		{
			name:  "returns the audit failure from the transaction",
			input: input,
			setupMock: func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, input).Return(created, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleCatalogueCategory, domain.AuditActionCreate, created.ID).Return(domain.AuditLog{}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name:  "returns repository failure without auditing",
			input: input,
			setupMock: func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, input).Return(domain.Category{}, createErr)
			},
			wantErr: createErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockCategoryRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			if tc.setupMock != nil {
				tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)
			}

			service := category.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			got, err := service.Create(ctx, tc.input, actorID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantCategory, got)
		})
	}
}

func TestService_List(t *testing.T) {
	ctx := context.Background()
	organizationID := "org-1"
	params := pagination.Params{Limit: 10, Offset: 5, Search: "bev"}
	listErr := errors.New("list categories failed")
	result := pagination.Result[domain.Category]{
		Data:  []domain.Category{{ID: "cat-1", OrganizationID: organizationID, Name: "Beverages"}},
		Total: 6,
	}

	tests := []struct {
		name       string
		setupMock  func(mockRepo *mock.MockCategoryRepository)
		wantResult pagination.Result[domain.Category]
		wantErr    error
	}{
		{
			name: "returns paginated categories for the organization",
			setupMock: func(mockRepo *mock.MockCategoryRepository) {
				mockRepo.EXPECT().List(ctx, organizationID, params).Return(result, nil)
			},
			wantResult: result,
			wantErr:    nil,
		},
		{
			name: "propagates repository failure",
			setupMock: func(mockRepo *mock.MockCategoryRepository) {
				mockRepo.EXPECT().List(ctx, organizationID, params).Return(pagination.Result[domain.Category]{}, listErr)
			},
			wantErr: listErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockCategoryRepository(ctrl)
			tc.setupMock(mockRepo)

			service := category.NewService(mockRepo, nil, nil)

			// When
			got, err := service.List(ctx, organizationID, params)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantResult, got)
		})
	}
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	organizationID := "org-1"
	categoryID := "cat-1"
	found := domain.Category{ID: categoryID, OrganizationID: organizationID, Name: "Beverages"}

	tests := []struct {
		name         string
		setupMock    func(mockRepo *mock.MockCategoryRepository)
		wantCategory domain.Category
		wantErr      error
	}{
		{
			name: "returns the requested category for the organization",
			setupMock: func(mockRepo *mock.MockCategoryRepository) {
				mockRepo.EXPECT().Find(ctx, organizationID, categoryID).Return(found, nil)
			},
			wantCategory: found,
			wantErr:      nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockCategoryRepository(ctrl)
			tc.setupMock(mockRepo)

			service := category.NewService(mockRepo, nil, nil)

			// When
			got, err := service.Find(ctx, organizationID, categoryID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantCategory, got)
		})
	}
}

func TestService_Delete(t *testing.T) {
	ctx := context.Background()
	organizationID := "org-1"
	categoryID := "cat-1"
	actorID := "user-1"

	tests := []struct {
		name      string
		setupMock func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager)
		wantErr   error
	}{
		{
			name: "rejects deletion of a non-empty category without auditing",
			setupMock: func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Delete(ctx, organizationID, categoryID).Return(domain.ErrCategoryNotEmpty)
			},
			wantErr: domain.ErrCategoryNotEmpty,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockCategoryRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions)

			service := category.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			err := service.Delete(ctx, organizationID, categoryID, actorID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestService_Update(t *testing.T) {
	ctx := context.Background()
	organizationID := "org-1"
	actorID := "user-1"
	childID := "cat-child"
	categoryToRename := domain.Category{
		ID:             "cat-1",
		OrganizationID: organizationID,
		Name:           "Beverages",
	}
	categoryToMove := domain.Category{
		ID:             "cat-parent",
		OrganizationID: organizationID,
		Name:           "Beverages",
		ParentID:       &childID,
	}

	tests := []struct {
		name         string
		input        domain.Category
		setupMock    func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger)
		wantCategory domain.Category
		wantErr      error
	}{
		{
			name:  "updates a root category and records an audit log",
			input: categoryToRename,
			setupMock: func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().LockHierarchy(ctx, organizationID).Return(nil)
				mockRepo.EXPECT().Update(ctx, categoryToRename).Return(categoryToRename, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleCatalogueCategory, domain.AuditActionUpdate, categoryToRename.ID).Return(domain.AuditLog{}, nil)
			},
			wantCategory: categoryToRename,
			wantErr:      nil,
		},
		{
			name:  "rejects moving a category under its descendant",
			input: categoryToMove,
			setupMock: func(mockRepo *mock.MockCategoryRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().LockHierarchy(ctx, organizationID).Return(nil)
				mockRepo.EXPECT().WouldCreateCycle(ctx, organizationID, categoryToMove.ID, childID).Return(true, nil)
			},
			wantErr: domain.ErrCategoryConflict,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockCategoryRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)

			service := category.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			got, err := service.Update(ctx, tc.input, actorID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantCategory, got)
		})
	}
}

func runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
