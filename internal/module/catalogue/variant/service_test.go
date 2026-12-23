package variant_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/variant"
	"bearuang/internal/module/catalogue/variant/mock"
	"bearuang/internal/pagination"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	description := "Large roast description"
	explicit := domain.ProductVariant{
		OrganizationID: "org-1", ProductID: "prod-1", CreatedBy: "user-1",
		Name: "Large", Description: &description, Price: 15000, Currency: "IDR", Stock: 10, SKU: "coffee-large", Status: domain.CatalogueStatusActive,
	}
	explicit.Status = domain.CatalogueStatusInactive
	initial := explicit
	explicit.Stock = 0
	created := explicit
	created.ID = "var-1"
	regular := domain.ProductVariant{
		OrganizationID: "org-1", ProductID: "prod-1", CreatedBy: "user-1",
		Name: "Regular", Price: 10000, Currency: "IDR", SKU: "coffee-regular", Status: domain.CatalogueStatusActive,
	}
	withoutDefaults := regular
	withoutDefaults.Currency, withoutDefaults.Status = "", ""
	createdRegular := regular
	createdRegular.ID = "var-1"
	missingParent := regular
	missingParent.ProductID = "prod-missing"

	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	tests := []struct {
		name      string
		input     domain.ProductVariant
		setupMock func(
			mockRepo *mock.MockVariantRepository,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantVariant domain.ProductVariant
		wantErr     error
	}{
		{
			name:  "creates variant with explicit status and currency and logs mutation inside transaction",
			input: initial,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, explicit).Return(created, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					explicit.CreatedBy,
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionCreate,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantVariant: created,
			wantErr:     nil,
		},
		{
			name:  "defaults status to active and currency to IDR and logs mutation inside transaction",
			input: withoutDefaults,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, regular).Return(createdRegular, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					withoutDefaults.CreatedBy,
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionCreate,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantVariant: createdRegular,
			wantErr:     nil,
		},
		{
			name:  "sku conflict does not log mutation",
			input: regular,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, regular).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)
			},
			wantErr: domain.ErrProductVariantSKUConflict,
		},
		{
			name:  "product not found does not log mutation",
			input: missingParent,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, missingParent).Return(domain.ProductVariant{}, domain.ErrProductNotFound)
			},
			wantErr: domain.ErrProductNotFound,
		},
		{
			name:  "storage failure does not log mutation",
			input: regular,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, regular).Return(domain.ProductVariant{}, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name:  "audit log failure fails transaction",
			input: regular,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, regular).Return(createdRegular, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					regular.CreatedBy,
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionCreate,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name:  "transaction failure",
			input: regular,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)
			},
			wantErr: transactionErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockVariantRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)

			service := variant.NewService(mockRepo, mockTransactions, nil, mockAuditLogs)

			// When
			got, err := service.Create(ctx, tc.input)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantVariant, got)
		})
	}
}

func TestService_CreateDefault(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	suffixErr := errors.New("random failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	baseVariant := domain.ProductVariant{
		OrganizationID: "org-1",
		ProductID:      "prod-1",
		Name:           "Iced Latte",
		Price:          0,
		Currency:       domain.DefaultCurrency,
		Stock:          0,
		SKU:            "iced-latte",
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      "user-1",
	}

	created := baseVariant
	created.ID = "var-1"

	expected := baseVariant
	expected.Status = domain.CatalogueStatusInactive
	createdInactive := expected
	createdInactive.ID = "var-1"

	withSuffix := baseVariant
	withSuffix.SKU = "iced-latte-4821"
	createdWithSuffix := withSuffix
	createdWithSuffix.ID = "var-2"

	tests := []struct {
		name      string
		status    domain.CatalogueStatus
		setupMock func(
			mockRepo *mock.MockVariantRepository,
			mockSuffixes *mock.MockRandomSuffixGenerator,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantVariant domain.ProductVariant
		wantErr     error
	}{
		{
			name:   "creates default variant with lowercased hyphenated sku and logs mutation inside transaction",
			status: "",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockSuffixes *mock.MockRandomSuffixGenerator,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				gomock.InOrder(
					mockRepo.EXPECT().Create(ctx, baseVariant).Return(created, nil),
					mockAuditLogs.EXPECT().Record(
						ctx,
						"user-1",
						domain.AuditModuleCatalogueVariant,
						domain.AuditActionCreate,
						"var-1",
					).Return(domain.AuditLog{ID: "log-1"}, nil),
				)
			},
			wantVariant: created,
			wantErr:     nil,
		},
		{
			name:   "preserves inactive status when passed and logs mutation",
			status: domain.CatalogueStatusInactive,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockSuffixes *mock.MockRandomSuffixGenerator,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				gomock.InOrder(
					mockRepo.EXPECT().Create(ctx, expected).Return(createdInactive, nil),
					mockAuditLogs.EXPECT().Record(
						ctx,
						"user-1",
						domain.AuditModuleCatalogueVariant,
						domain.AuditActionCreate,
						"var-1",
					).Return(domain.AuditLog{ID: "log-1"}, nil),
				)
			},
			wantVariant: createdInactive,
			wantErr:     nil,
		},
		{
			name:   "retries with random suffix on sku conflict and logs mutation once",
			status: domain.CatalogueStatusActive,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockSuffixes *mock.MockRandomSuffixGenerator,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				gomock.InOrder(
					mockRepo.EXPECT().Create(ctx, baseVariant).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict),
					mockSuffixes.EXPECT().Next().Return("4821", nil),
					mockRepo.EXPECT().Create(ctx, withSuffix).Return(createdWithSuffix, nil),
					mockAuditLogs.EXPECT().Record(
						ctx,
						"user-1",
						domain.AuditModuleCatalogueVariant,
						domain.AuditActionCreate,
						"var-2",
					).Return(domain.AuditLog{ID: "log-1"}, nil),
				)
			},
			wantVariant: createdWithSuffix,
			wantErr:     nil,
		},
		{
			name:   "returns conflict after max retries exhausted without logging mutation",
			status: domain.CatalogueStatusActive,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockSuffixes *mock.MockRandomSuffixGenerator,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, baseVariant).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)
				for range 5 {
					mockSuffixes.EXPECT().Next().Return("9999", nil)
					retryVariant := baseVariant
					retryVariant.SKU = "iced-latte-9999"
					mockRepo.EXPECT().Create(ctx, retryVariant).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)
				}
			},
			wantErr: domain.ErrProductVariantSKUConflict,
		},
		{
			name:   "returns error when suffix generator fails without logging mutation",
			status: domain.CatalogueStatusActive,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockSuffixes *mock.MockRandomSuffixGenerator,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				gomock.InOrder(
					mockRepo.EXPECT().Create(ctx, baseVariant).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict),
					mockSuffixes.EXPECT().Next().Return("", suffixErr),
				)
			},
			wantErr: suffixErr,
		},
		{
			name:   "does not retry on non-conflict storage error and does not log mutation",
			status: domain.CatalogueStatusActive,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockSuffixes *mock.MockRandomSuffixGenerator,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, baseVariant).Return(domain.ProductVariant{}, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name:   "audit log failure fails transaction",
			status: domain.CatalogueStatusActive,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockSuffixes *mock.MockRandomSuffixGenerator,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				gomock.InOrder(
					mockRepo.EXPECT().Create(ctx, baseVariant).Return(created, nil),
					mockAuditLogs.EXPECT().Record(
						ctx,
						"user-1",
						domain.AuditModuleCatalogueVariant,
						domain.AuditActionCreate,
						"var-1",
					).Return(domain.AuditLog{}, auditErr),
				)
			},
			wantErr: auditErr,
		},
		{
			name:   "transaction failure",
			status: domain.CatalogueStatusActive,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockSuffixes *mock.MockRandomSuffixGenerator,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)
			},
			wantErr: transactionErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockVariantRepository(ctrl)
			mockSuffixes := mock.NewMockRandomSuffixGenerator(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockSuffixes, mockTransactions, mockAuditLogs)

			service := variant.NewService(mockRepo, mockTransactions, mockSuffixes, mockAuditLogs)

			// When
			got, err := service.CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", tc.status)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantVariant, got)
		})
	}
}

func TestService_ListByProductPaginated(t *testing.T) {
	ctx := context.Background()
	params := pagination.Params{Limit: 5, Offset: 10, Search: "coffee"}
	storageErr := errors.New("storage failed")

	tests := []struct {
		name         string
		setupMock    func(mockRepo *mock.MockVariantRepository)
		wantVariants pagination.Result[domain.ProductVariant]
		wantErr      error
	}{
		{
			name: "returns variants",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().ListByProductPaginated(ctx, "org-1", "prod-1", params).Return(pagination.Result[domain.ProductVariant]{Data: []domain.ProductVariant{{ID: "var-1", ProductID: "prod-1"}}, Total: 11}, nil)
			},
			wantVariants: pagination.Result[domain.ProductVariant]{Data: []domain.ProductVariant{{ID: "var-1", ProductID: "prod-1"}}, Total: 11},
			wantErr:      nil,
		},
		{
			name: "returns empty list",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().ListByProductPaginated(ctx, "org-1", "prod-1", params).Return(pagination.Result[domain.ProductVariant]{Data: []domain.ProductVariant{}, Total: 4}, nil)
			},
			wantVariants: pagination.Result[domain.ProductVariant]{Data: []domain.ProductVariant{}, Total: 4},
			wantErr:      nil,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().ListByProductPaginated(ctx, "org-1", "prod-1", params).Return(pagination.Result[domain.ProductVariant]{}, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockVariantRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := variant.NewService(mockRepo, nil, nil, nil)

			// When
			got, err := service.ListByProductPaginated(ctx, "org-1", "prod-1", params)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantVariants, got)
		})
	}
}

func TestService_ListByProduct(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	variants := []domain.ProductVariant{{ID: "var-1", ProductID: "prod-1", Name: "Regular", SKU: "regular"}}

	tests := []struct {
		name         string
		setupMock    func(mockRepo *mock.MockVariantRepository)
		wantVariants []domain.ProductVariant
		wantErr      error
	}{
		{
			name: "returns variants",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().ListByProduct(ctx, "org-1", "prod-1").Return(variants, nil)
			},
			wantVariants: variants,
			wantErr:      nil,
		},
		{
			name: "returns empty list",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().ListByProduct(ctx, "org-1", "prod-1").Return([]domain.ProductVariant{}, nil)
			},
			wantVariants: []domain.ProductVariant{},
			wantErr:      nil,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().ListByProduct(ctx, "org-1", "prod-1").Return(nil, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockVariantRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := variant.NewService(mockRepo, nil, nil, nil)

			// When
			got, err := service.ListByProduct(ctx, "org-1", "prod-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantVariants, got)
		})
	}
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	v := domain.ProductVariant{ID: "var-1", OrganizationID: "org-1", ProductID: "prod-1", Name: "Regular", SKU: "regular"}

	tests := []struct {
		name        string
		setupMock   func(mockRepo *mock.MockVariantRepository)
		wantVariant domain.ProductVariant
		wantErr     error
	}{
		{
			name: "returns variant",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().Find(ctx, "org-1", "prod-1", "var-1").Return(v, nil)
			},
			wantVariant: v,
			wantErr:     nil,
		},
		{
			name: "not found",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().Find(ctx, "org-1", "prod-1", "var-1").Return(domain.ProductVariant{}, domain.ErrProductVariantNotFound)
			},
			wantErr: domain.ErrProductVariantNotFound,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockVariantRepository) {
				mockRepo.EXPECT().Find(ctx, "org-1", "prod-1", "var-1").Return(domain.ProductVariant{}, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockVariantRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := variant.NewService(mockRepo, nil, nil, nil)

			// When
			got, err := service.Find(ctx, "org-1", "prod-1", "var-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantVariant, got)
		})
	}
}

func TestService_Update(t *testing.T) {
	ctx := context.Background()
	description := "Updated variant description"
	input := domain.ProductVariant{
		OrganizationID: "org-1", ProductID: "prod-1", CreatedBy: "",
		Name: "Large", Description: &description, Price: 15000, Currency: "IDR", Stock: 10, SKU: "coffee-large", Status: domain.CatalogueStatusActive,
	}
	input.ID = "var-1"
	missing := input
	missing.ID = "var-missing"
	conflict := input
	conflict.SKU = "taken-sku"
	updated := input
	updated.Name, updated.SKU = "Large Updated", "coffee-large-v2"
	updated.Price = 20000
	updated.Status = domain.CatalogueStatusInactive
	withoutCurrency := updated
	withoutCurrency.Currency = ""
	withoutCurrency.Stock = 0
	metadata := withoutCurrency
	metadata.Currency = "IDR"

	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	tests := []struct {
		name      string
		input     domain.ProductVariant
		setupMock func(
			mockRepo *mock.MockVariantRepository,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantVariant domain.ProductVariant
		wantErr     error
	}{
		{
			name:  "updates variant, defaults currency to IDR, and logs mutation inside transaction",
			input: withoutCurrency,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, metadata).Return(updated, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionUpdate,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantVariant: updated,
			wantErr:     nil,
		},
		{
			name:  "not found",
			input: missing,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, missing).Return(domain.ProductVariant{}, domain.ErrProductVariantNotFound)
			},
			wantErr: domain.ErrProductVariantNotFound,
		},
		{
			name:  "sku conflict",
			input: conflict,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, conflict).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)
			},
			wantErr: domain.ErrProductVariantSKUConflict,
		},
		{
			name:  "storage failure",
			input: input,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, input).Return(domain.ProductVariant{}, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name:  "audit log failure fails transaction",
			input: input,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, input).Return(input, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionUpdate,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name:  "transaction failure",
			input: input,
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)
			},
			wantErr: transactionErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockVariantRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)

			service := variant.NewService(mockRepo, mockTransactions, nil, mockAuditLogs)

			// When
			got, err := service.Update(ctx, tc.input, "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantVariant, got)
		})
	}
}

func TestService_SoftDelete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	tests := []struct {
		name      string
		setupMock func(
			mockRepo *mock.MockVariantRepository,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantErr error
	}{
		{
			name: "soft deletes variant and logs mutation inside transaction",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, "org-1", "prod-1", "var-1").Return(nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionSoftDelete,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantErr: nil,
		},
		{
			name: "not found",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, "org-1", "prod-1", "var-1").Return(domain.ErrProductVariantNotFound)
			},
			wantErr: domain.ErrProductVariantNotFound,
		},
		{
			name: "storage failure",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, "org-1", "prod-1", "var-1").Return(storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "audit log failure fails transaction",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, "org-1", "prod-1", "var-1").Return(nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionSoftDelete,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name: "transaction failure",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)
			},
			wantErr: transactionErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockVariantRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)

			service := variant.NewService(mockRepo, mockTransactions, nil, mockAuditLogs)

			// When
			err := service.SoftDelete(ctx, "org-1", "prod-1", "var-1", "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestService_SoftDeleteByProduct(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	deletedIDs := []string{"var-1", "var-2"}

	tests := []struct {
		name      string
		setupMock func(
			mockRepo *mock.MockVariantRepository,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantErr error
	}{
		{
			name: "soft deletes multiple variants by product and logs each mutation inside transaction",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1").Return(deletedIDs, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionSoftDelete,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionSoftDelete,
					"var-2",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantErr: nil,
		},
		{
			name: "soft deletes zero variants without logging mutations",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1").Return([]string{}, nil)
			},
			wantErr: nil,
		},
		{
			name: "storage failure",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1").Return(nil, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "audit log failure fails transaction",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1").Return(deletedIDs, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionSoftDelete,
					"var-1",
				).Return(domain.AuditLog{}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name: "transaction failure",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)
			},
			wantErr: transactionErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockVariantRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)

			service := variant.NewService(mockRepo, mockTransactions, nil, mockAuditLogs)

			// When
			err := service.SoftDeleteByProduct(ctx, "org-1", "prod-1", "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestService_PermanentDelete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")
	now := time.Now()

	tests := []struct {
		name      string
		setupMock func(
			mockRepo *mock.MockVariantRepository,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantErr error
	}{
		{
			name: "permanently deletes soft-deleted variant and logs mutation inside transaction",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1", "var-1").Return(domain.ProductVariant{ID: "var-1", DeletedAt: &now}, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, "org-1", "prod-1", "var-1").Return(nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionPermanentDelete,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantErr: nil,
		},
		{
			name: "rejects permanent delete when variant is not soft-deleted",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1", "var-1").Return(domain.ProductVariant{ID: "var-1", DeletedAt: nil}, nil)
			},
			wantErr: domain.ErrProductVariantNotSoftDeleted,
		},
		{
			name: "variant not found",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1", "var-1").Return(domain.ProductVariant{}, domain.ErrProductVariantNotFound)
			},
			wantErr: domain.ErrProductVariantNotFound,
		},
		{
			name: "findAny storage failure",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1", "var-1").Return(domain.ProductVariant{}, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "permanent delete storage failure",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1", "var-1").Return(domain.ProductVariant{ID: "var-1", DeletedAt: &now}, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, "org-1", "prod-1", "var-1").Return(storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "audit log failure fails transaction",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1", "var-1").Return(domain.ProductVariant{ID: "var-1", DeletedAt: &now}, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, "org-1", "prod-1", "var-1").Return(nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueVariant,
					domain.AuditActionPermanentDelete,
					"var-1",
				).Return(domain.AuditLog{ID: "log-1"}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name: "transaction failure",
			setupMock: func(
				mockRepo *mock.MockVariantRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)
			},
			wantErr: transactionErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockVariantRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)

			service := variant.NewService(mockRepo, mockTransactions, nil, mockAuditLogs)

			// When
			err := service.PermanentDelete(ctx, "org-1", "prod-1", "var-1", "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestStockDeletionConflict(t *testing.T) {
	for _, operation := range []string{"soft", "by product", "permanent"} {
		t.Run(operation, func(t *testing.T) {
			ctx := t.Context()
			ctrl := gomock.NewController(t)
			repo := mock.NewMockVariantRepository(ctrl)
			tx := mock.NewMockTransactionManager(ctrl)
			svc := variant.NewService(repo, tx, nil, mock.NewMockAuditLogger(ctrl))
			tx.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
			var err error
			switch operation {
			case "soft":
				repo.EXPECT().SoftDelete(ctx, "org", "product", "variant").Return(domain.ErrStockConflict)
				err = svc.SoftDelete(ctx, "org", "product", "variant", "actor")
			case "by product":
				repo.EXPECT().SoftDeleteByProduct(ctx, "org", "product").Return(nil, domain.ErrStockConflict)
				err = svc.SoftDeleteByProduct(ctx, "org", "product", "actor")
			case "permanent":
				now := time.Now()
				repo.EXPECT().FindAny(ctx, "org", "product", "variant").Return(domain.ProductVariant{DeletedAt: &now}, nil)
				repo.EXPECT().PermanentDelete(ctx, "org", "product", "variant").Return(domain.ErrStockConflict)
				err = svc.PermanentDelete(ctx, "org", "product", "variant", "actor")
			}
			require.ErrorIs(t, err, domain.ErrStockConflict)
		})
	}
}

func runInTransaction(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }
