package warehouse_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/inventory/warehouse"
	"bearuang/internal/module/inventory/warehouse/mock"
	"bearuang/internal/pagination"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	actorID := "user-1"
	createErr := errors.New("create warehouse failed")
	auditErr := errors.New("record audit log failed")

	input := domain.Warehouse{OrganizationID: "org-1", Name: "Main Warehouse"}
	trimmedInput := input
	created := input
	created.ID = "wh-1"

	tests := []struct {
		name          string
		input         domain.Warehouse
		setupMock     func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger)
		wantWarehouse domain.Warehouse
		wantErr       error
	}{
		{
			name:  "creates and audits a warehouse in a transaction",
			input: input,
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, trimmedInput).Return(created, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionCreate, created.ID).Return(domain.AuditLog{}, nil)
			},
			wantWarehouse: created,
			wantErr:       nil,
		},
		{
			name:  "trims surrounding whitespace before creating",
			input: domain.Warehouse{OrganizationID: "org-1", Name: "  Main Warehouse  "},
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, trimmedInput).Return(created, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionCreate, created.ID).Return(domain.AuditLog{}, nil)
			},
			wantWarehouse: created,
			wantErr:       nil,
		},
		{
			name:    "rejects a blank name without side effects",
			input:   domain.Warehouse{OrganizationID: "org-1", Name: "   "},
			wantErr: domain.ErrWarehouseInvalidInput,
		},
		{
			name:  "returns repository failure without auditing",
			input: input,
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, trimmedInput).Return(domain.Warehouse{}, createErr)
			},
			wantErr: createErr,
		},
		{
			name:  "returns audit failure from the transaction",
			input: input,
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, trimmedInput).Return(created, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionCreate, created.ID).Return(domain.AuditLog{}, auditErr)
			},
			wantErr: auditErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockWarehouseRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			if tc.setupMock != nil {
				tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)
			}

			svc := warehouse.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			got, err := svc.Create(ctx, tc.input, actorID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantWarehouse, got)
		})
	}
}

func TestService_List(t *testing.T) {
	ctx := context.Background()
	organizationID := "org-1"
	params := pagination.Params{Limit: 10, Offset: 0, Search: "main"}
	listErr := errors.New("list warehouses failed")
	result := pagination.Result[domain.Warehouse]{
		Data:  []domain.Warehouse{{ID: "wh-1", OrganizationID: organizationID, Name: "Main Warehouse"}},
		Total: 1,
	}

	tests := []struct {
		name       string
		setupMock  func(mockRepo *mock.MockWarehouseRepository)
		wantResult pagination.Result[domain.Warehouse]
		wantErr    error
	}{
		{
			name: "returns paginated warehouses for the organization",
			setupMock: func(mockRepo *mock.MockWarehouseRepository) {
				mockRepo.EXPECT().List(ctx, organizationID, params).Return(result, nil)
			},
			wantResult: result,
			wantErr:    nil,
		},
		{
			name: "propagates repository failure",
			setupMock: func(mockRepo *mock.MockWarehouseRepository) {
				mockRepo.EXPECT().List(ctx, organizationID, params).Return(pagination.Result[domain.Warehouse]{}, listErr)
			},
			wantErr: listErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockWarehouseRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			if tc.setupMock != nil {
				tc.setupMock(mockRepo)
			}

			svc := warehouse.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			got, err := svc.List(ctx, organizationID, params)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantResult, got)
		})
	}
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	organizationID := "org-1"
	warehouseID := "wh-1"
	found := domain.Warehouse{ID: warehouseID, OrganizationID: organizationID, Name: "Main Warehouse"}

	tests := []struct {
		name          string
		setupMock     func(mockRepo *mock.MockWarehouseRepository)
		wantWarehouse domain.Warehouse
		wantErr       error
	}{
		{
			name: "returns warehouse within the organization",
			setupMock: func(mockRepo *mock.MockWarehouseRepository) {
				mockRepo.EXPECT().Find(ctx, organizationID, warehouseID).Return(found, nil)
			},
			wantWarehouse: found,
			wantErr:       nil,
		},
		{
			name: "propagates not found error",
			setupMock: func(mockRepo *mock.MockWarehouseRepository) {
				mockRepo.EXPECT().Find(ctx, organizationID, warehouseID).Return(domain.Warehouse{}, domain.ErrWarehouseNotFound)
			},
			wantErr: domain.ErrWarehouseNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockWarehouseRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			if tc.setupMock != nil {
				tc.setupMock(mockRepo)
			}

			svc := warehouse.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			got, err := svc.Find(ctx, organizationID, warehouseID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantWarehouse, got)
		})
	}
}

func TestService_Update(t *testing.T) {
	ctx := context.Background()
	actorID := "user-1"
	updateErr := errors.New("update warehouse failed")
	auditErr := errors.New("record audit log failed")

	input := domain.Warehouse{ID: "wh-1", OrganizationID: "org-1", Name: "North Hub"}
	updated := input

	tests := []struct {
		name          string
		input         domain.Warehouse
		setupMock     func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger)
		wantWarehouse domain.Warehouse
		wantErr       error
	}{
		{
			name:  "updates and audits a warehouse in a transaction",
			input: input,
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, input).Return(updated, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionUpdate, updated.ID).Return(domain.AuditLog{}, nil)
			},
			wantWarehouse: updated,
			wantErr:       nil,
		},
		{
			name:  "trims surrounding whitespace before updating",
			input: domain.Warehouse{ID: "wh-1", OrganizationID: "org-1", Name: "  North Hub  "},
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, input).Return(updated, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionUpdate, updated.ID).Return(domain.AuditLog{}, nil)
			},
			wantWarehouse: updated,
			wantErr:       nil,
		},
		{
			name:    "rejects a blank name without side effects",
			input:   domain.Warehouse{ID: "wh-1", OrganizationID: "org-1", Name: "   "},
			wantErr: domain.ErrWarehouseInvalidInput,
		},
		{
			name:  "returns not found error without auditing",
			input: input,
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, input).Return(domain.Warehouse{}, domain.ErrWarehouseNotFound)
			},
			wantErr: domain.ErrWarehouseNotFound,
		},
		{
			name:  "returns repository failure without auditing",
			input: input,
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, input).Return(domain.Warehouse{}, updateErr)
			},
			wantErr: updateErr,
		},
		{
			name:  "returns audit failure from the transaction",
			input: input,
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, input).Return(updated, nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionUpdate, updated.ID).Return(domain.AuditLog{}, auditErr)
			},
			wantErr: auditErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockWarehouseRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			if tc.setupMock != nil {
				tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)
			}

			svc := warehouse.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			got, err := svc.Update(ctx, tc.input, actorID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantWarehouse, got)
		})
	}
}

func TestService_SoftDelete(t *testing.T) {
	ctx := context.Background()
	organizationID := "org-1"
	warehouseID := "wh-1"
	actorID := "user-1"
	deleteErr := errors.New("soft delete warehouse failed")
	auditErr := errors.New("record audit log failed")

	tests := []struct {
		name      string
		setupMock func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger)
		wantErr   error
	}{
		{
			name: "soft deletes and audits a warehouse in a transaction",
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, organizationID, warehouseID).Return(nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionSoftDelete, warehouseID).Return(domain.AuditLog{}, nil)
			},
			wantErr: nil,
		},
		{
			name: "returns repository failure without auditing",
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, organizationID, warehouseID).Return(deleteErr)
			},
			wantErr: deleteErr,
		},
		{
			name: "returns audit failure from the transaction",
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, organizationID, warehouseID).Return(nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionSoftDelete, warehouseID).Return(domain.AuditLog{}, auditErr)
			},
			wantErr: auditErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockWarehouseRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			if tc.setupMock != nil {
				tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)
			}

			svc := warehouse.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			err := svc.SoftDelete(ctx, organizationID, warehouseID, actorID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestService_PermanentDelete(t *testing.T) {
	ctx := context.Background()
	organizationID := "org-1"
	warehouseID := "wh-1"
	actorID := "user-1"
	deletedAt := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	activeWarehouse := domain.Warehouse{ID: warehouseID, OrganizationID: organizationID, Name: "Main Warehouse"}
	deletedWarehouse := domain.Warehouse{ID: warehouseID, OrganizationID: organizationID, Name: "Main Warehouse", DeletedAt: &deletedAt}
	deleteErr := errors.New("permanent delete warehouse failed")
	auditErr := errors.New("record audit log failed")

	tests := []struct {
		name      string
		setupMock func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger)
		wantErr   error
	}{
		{
			name: "permanently deletes and audits a soft-deleted warehouse in a transaction",
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, organizationID, warehouseID).Return(deletedWarehouse, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, organizationID, warehouseID).Return(nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionPermanentDelete, warehouseID).Return(domain.AuditLog{}, nil)
			},
			wantErr: nil,
		},
		{
			name: "rejects permanent delete when warehouse is not soft deleted",
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, organizationID, warehouseID).Return(activeWarehouse, nil)
			},
			wantErr: domain.ErrWarehouseNotSoftDeleted,
		},
		{
			name: "returns not found error when warehouse does not exist",
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, organizationID, warehouseID).Return(domain.Warehouse{}, domain.ErrWarehouseNotFound)
			},
			wantErr: domain.ErrWarehouseNotFound,
		},
		{
			name: "returns repository failure without auditing",
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, _ *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, organizationID, warehouseID).Return(deletedWarehouse, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, organizationID, warehouseID).Return(deleteErr)
			},
			wantErr: deleteErr,
		},
		{
			name: "returns audit failure from the transaction",
			setupMock: func(mockRepo *mock.MockWarehouseRepository, mockTransactions *mock.MockTransactionManager, mockAuditLogs *mock.MockAuditLogger) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, organizationID, warehouseID).Return(deletedWarehouse, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, organizationID, warehouseID).Return(nil)
				mockAuditLogs.EXPECT().Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionPermanentDelete, warehouseID).Return(domain.AuditLog{}, auditErr)
			},
			wantErr: auditErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockWarehouseRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			if tc.setupMock != nil {
				tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)
			}

			svc := warehouse.NewService(mockRepo, mockTransactions, mockAuditLogs)

			// When
			err := svc.PermanentDelete(ctx, organizationID, warehouseID, actorID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestStockDeletionConflict(t *testing.T) {
	for _, operation := range []string{"soft", "permanent"} {
		t.Run(operation, func(t *testing.T) {
			ctx := t.Context()
			ctrl := gomock.NewController(t)
			repo := mock.NewMockWarehouseRepository(ctrl)
			tx := mock.NewMockTransactionManager(ctrl)
			svc := warehouse.NewService(repo, tx, mock.NewMockAuditLogger(ctrl))
			tx.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
			var err error
			if operation == "soft" {
				repo.EXPECT().SoftDelete(ctx, "org", "warehouse").Return(domain.ErrStockConflict)
				err = svc.SoftDelete(ctx, "org", "warehouse", "actor")
			} else {
				now := time.Now()
				repo.EXPECT().FindAny(ctx, "org", "warehouse").Return(domain.Warehouse{DeletedAt: &now}, nil)
				repo.EXPECT().PermanentDelete(ctx, "org", "warehouse").Return(domain.ErrStockConflict)
				err = svc.PermanentDelete(ctx, "org", "warehouse", "actor")
			}
			require.ErrorIs(t, err, domain.ErrStockConflict)
		})
	}
}

func runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
