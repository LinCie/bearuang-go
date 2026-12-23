package product_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/product"
	"bearuang/internal/module/catalogue/product/mock"
	"bearuang/internal/pagination"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("product storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	latte := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Iced Latte", Description: "Smooth and creamy"}
	expectedProduct := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Iced Latte", Description: "Smooth and creamy", Status: domain.CatalogueStatusActive}
	createdLatte := expectedProduct
	createdLatte.ID = "prod-1"
	defaultVariant := domain.ProductVariant{
		ID:             "var-1",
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

	createdLatteWithVariants := createdLatte
	createdLatteWithVariants.Variants = []domain.ProductVariant{defaultVariant}

	inactiveCoffee := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee", Status: domain.CatalogueStatusInactive}
	createdCoffee := inactiveCoffee
	createdCoffee.ID = "prod-1"

	inputVariants := []domain.ProductVariant{
		{Name: "Hot", Price: 12000, Stock: 5, SKU: "coffee-hot"},
		{Name: "Iced", Price: 15000, Stock: 3, SKU: "coffee-iced", Status: domain.CatalogueStatusInactive},
	}
	expectedV1 := domain.ProductVariant{OrganizationID: "org-1", ProductID: "prod-1", Name: "Hot", Price: 12000, SKU: "coffee-hot", CreatedBy: "user-1"}
	expectedV2 := domain.ProductVariant{OrganizationID: "org-1", ProductID: "prod-1", Name: "Iced", Price: 15000, SKU: "coffee-iced", Status: domain.CatalogueStatusInactive, CreatedBy: "user-1"}
	createdV1 := expectedV1
	createdV1.ID = "var-1"
	createdV1.Currency = domain.DefaultCurrency
	createdV1.Status = domain.CatalogueStatusActive
	createdV2 := expectedV2
	createdV2.ID = "var-2"
	createdV2.Currency = domain.DefaultCurrency

	createdCoffeeWithVariants := createdCoffee
	createdCoffeeWithVariants.Variants = []domain.ProductVariant{createdV1, createdV2}

	input := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee", Status: domain.CatalogueStatusActive}
	createdProduct := input
	createdProduct.ID = "prod-1"

	tests := []struct {
		name      string
		input     domain.Product
		variants  []domain.ProductVariant
		setupMock func(
			mockRepo *mock.MockProductRepository,
			mockVariants *mock.MockVariantService,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantProduct domain.Product
		wantErr     error
	}{
		{
			name:  "creates product with default variant and logs mutation inside transaction",
			input: latte,
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				gomock.InOrder(
					mockRepo.EXPECT().Create(ctx, expectedProduct).Return(createdLatte, nil),
					mockVariants.EXPECT().CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusActive).Return(defaultVariant, nil),
					mockAuditLogs.EXPECT().Record(
						ctx,
						"user-1",
						domain.AuditModuleCatalogueProduct,
						domain.AuditActionCreate,
						"prod-1",
					).Return(domain.AuditLog{ID: "log-1"}, nil),
				)
			},
			wantProduct: createdLatteWithVariants,
			wantErr:     nil,
		},
		{
			name:     "creates product with explicit variants and logs mutation inside transaction",
			input:    inactiveCoffee,
			variants: inputVariants,
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				gomock.InOrder(
					mockRepo.EXPECT().Create(ctx, inactiveCoffee).Return(createdCoffee, nil),
					mockVariants.EXPECT().Create(ctx, expectedV1).Return(createdV1, nil),
					mockVariants.EXPECT().Create(ctx, expectedV2).Return(createdV2, nil),
					mockAuditLogs.EXPECT().Record(
						ctx,
						"user-1",
						domain.AuditModuleCatalogueProduct,
						domain.AuditActionCreate,
						"prod-1",
					).Return(domain.AuditLog{ID: "log-1"}, nil),
				)
			},
			wantProduct: createdCoffeeWithVariants,
			wantErr:     nil,
		},
		{
			name:  "product creation fails without logging mutation",
			input: input,
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, input).Return(domain.Product{}, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name:     "explicit variant sku conflict fails transaction without logging mutation",
			input:    input,
			variants: []domain.ProductVariant{{Name: "Hot", SKU: "dup-sku"}},
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, input).Return(createdProduct, nil)
				mockVariants.EXPECT().Create(ctx, domain.ProductVariant{
					OrganizationID: "org-1",
					ProductID:      "prod-1",
					Name:           "Hot",
					SKU:            "dup-sku",
					CreatedBy:      "user-1",
				}).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)
			},
			wantErr: domain.ErrProductVariantSKUConflict,
		},
		{
			name:  "default variant creation fails without logging mutation",
			input: input,
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Create(ctx, input).Return(createdProduct, nil)
				mockVariants.EXPECT().CreateDefault(ctx, "org-1", "prod-1", "Coffee", "user-1", domain.CatalogueStatusActive).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)
			},
			wantErr: domain.ErrProductVariantSKUConflict,
		},
		{
			name:  "audit log failure fails transaction on create",
			input: input,
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				gomock.InOrder(
					mockRepo.EXPECT().Create(ctx, input).Return(createdProduct, nil),
					mockVariants.EXPECT().CreateDefault(ctx, "org-1", "prod-1", "Coffee", "user-1", domain.CatalogueStatusActive).Return(domain.ProductVariant{ID: "var-1"}, nil),
					mockAuditLogs.EXPECT().Record(
						ctx,
						"user-1",
						domain.AuditModuleCatalogueProduct,
						domain.AuditActionCreate,
						"prod-1",
					).Return(domain.AuditLog{}, auditErr),
				)
			},
			wantErr: auditErr,
		},
		{
			name:  "transaction fails",
			input: domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee"},
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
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
			mockRepo := mock.NewMockProductRepository(ctrl)
			mockVariants := mock.NewMockVariantService(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockVariants, mockTransactions, mockAuditLogs)

			service := product.NewService(mockRepo, mockTransactions, mockVariants, mockAuditLogs)

			// When
			got, err := service.Create(ctx, tc.input, tc.variants)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantProduct, got)
		})
	}
}

func TestService_List(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("product storage failed")
	products := []domain.Product{{ID: "prod-1", OrganizationID: "org-1", Name: "Coffee", Status: domain.CatalogueStatusActive}}

	tests := []struct {
		name         string
		categoryID   string
		setupMock    func(mockRepo *mock.MockProductRepository, params product.ListParams)
		wantProducts pagination.Result[domain.Product]
		wantErr      error
	}{
		{
			name:       "returns products",
			categoryID: "01912345-1234-7123-8123-123456789abc",
			setupMock: func(mockRepo *mock.MockProductRepository, params product.ListParams) {
				mockRepo.EXPECT().List(ctx, "org-1", params).Return(pagination.Result[domain.Product]{Data: products, Total: 11}, nil)
			},
			wantProducts: pagination.Result[domain.Product]{Data: products, Total: 11},
			wantErr:      nil,
		},
		{
			name: "returns empty list",
			setupMock: func(mockRepo *mock.MockProductRepository, params product.ListParams) {
				mockRepo.EXPECT().List(ctx, "org-1", params).Return(pagination.Result[domain.Product]{Data: []domain.Product{}, Total: 4}, nil)
			},
			wantProducts: pagination.Result[domain.Product]{Data: []domain.Product{}, Total: 4},
			wantErr:      nil,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockProductRepository, params product.ListParams) {
				mockRepo.EXPECT().List(ctx, "org-1", params).Return(pagination.Result[domain.Product]{}, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockProductRepository(gomock.NewController(t))
			params := product.ListParams{Params: pagination.Params{Limit: 5, Offset: 10, Search: "coffee"}}
			params.CategoryID = tc.categoryID
			tc.setupMock(mockRepo, params)

			service := product.NewService(mockRepo, nil, nil, nil)

			// When
			got, err := service.List(ctx, "org-1", params)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantProducts, got)
		})
	}
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("storage failed")
	p := domain.Product{ID: "prod-1", OrganizationID: "org-1", Name: "Coffee", Status: domain.CatalogueStatusActive}
	vs := []domain.ProductVariant{{ID: "var-1", ProductID: "prod-1", Name: "Regular", SKU: "coffee"}}

	expected := p
	expected.Variants = vs

	tests := []struct {
		name        string
		setupMock   func(mockRepo *mock.MockProductRepository, mockVariants *mock.MockVariantService)
		wantProduct domain.Product
		wantErr     error
	}{
		{
			name: "returns product with variants",
			setupMock: func(mockRepo *mock.MockProductRepository, mockVariants *mock.MockVariantService) {
				mockRepo.EXPECT().Find(ctx, "org-1", "prod-1").Return(p, nil)
				mockVariants.EXPECT().ListByProduct(ctx, "org-1", "prod-1").Return(vs, nil)
			},
			wantProduct: expected,
			wantErr:     nil,
		},
		{
			name: "product not found",
			setupMock: func(mockRepo *mock.MockProductRepository, mockVariants *mock.MockVariantService) {
				mockRepo.EXPECT().Find(ctx, "org-1", "prod-1").Return(domain.Product{}, domain.ErrProductNotFound)
			},
			wantErr: domain.ErrProductNotFound,
		},
		{
			name: "product storage failure",
			setupMock: func(mockRepo *mock.MockProductRepository, mockVariants *mock.MockVariantService) {
				mockRepo.EXPECT().Find(ctx, "org-1", "prod-1").Return(domain.Product{}, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "variants list failure",
			setupMock: func(mockRepo *mock.MockProductRepository, mockVariants *mock.MockVariantService) {
				mockRepo.EXPECT().Find(ctx, "org-1", "prod-1").Return(p, nil)
				mockVariants.EXPECT().ListByProduct(ctx, "org-1", "prod-1").Return(nil, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockRepo := mock.NewMockProductRepository(ctrl)
			mockVariants := mock.NewMockVariantService(ctrl)
			tc.setupMock(mockRepo, mockVariants)

			service := product.NewService(mockRepo, nil, mockVariants, nil)

			// When
			got, err := service.Find(ctx, "org-1", "prod-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantProduct, got)
		})
	}
}

func TestService_Update(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("product storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")
	p := domain.Product{ID: "prod-1", OrganizationID: "org-1", Name: "Coffee Updated", Description: "Newly updated description", Status: domain.CatalogueStatusInactive}

	tests := []struct {
		name      string
		setupMock func(
			mockRepo *mock.MockProductRepository,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantProduct domain.Product
		wantErr     error
	}{
		{
			name: "updates product and logs mutation inside transaction",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, p).Return(p, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueProduct,
					domain.AuditActionUpdate,
					"prod-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantProduct: p,
			wantErr:     nil,
		},
		{
			name: "not found",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, p).Return(domain.Product{}, domain.ErrProductNotFound)
			},
			wantErr: domain.ErrProductNotFound,
		},
		{
			name: "storage failure",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, p).Return(domain.Product{}, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "audit log failure fails transaction",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().Update(ctx, p).Return(p, nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueProduct,
					domain.AuditActionUpdate,
					"prod-1",
				).Return(domain.AuditLog{ID: "log-1"}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name: "transaction failure",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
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
			mockRepo := mock.NewMockProductRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)

			service := product.NewService(mockRepo, mockTransactions, nil, mockAuditLogs)

			// When
			got, err := service.Update(ctx, p, "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantProduct, got)
		})
	}
}

func TestService_SoftDelete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	tests := []struct {
		name      string
		setupMock func(
			mockRepo *mock.MockProductRepository,
			mockVariants *mock.MockVariantService,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantErr error
	}{
		{
			name: "soft deletes product, its variants, and logs mutation inside transaction",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, "org-1", "prod-1").Return(nil)
				mockVariants.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1", "user-1").Return(nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueProduct,
					domain.AuditActionSoftDelete,
					"prod-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantErr: nil,
		},
		{
			name: "product not found",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, "org-1", "prod-1").Return(domain.ErrProductNotFound)
			},
			wantErr: domain.ErrProductNotFound,
		},
		{
			name: "variants soft delete failure",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, "org-1", "prod-1").Return(nil)
				mockVariants.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1", "user-1").Return(storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "audit log failure fails transaction",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().SoftDelete(ctx, "org-1", "prod-1").Return(nil)
				mockVariants.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1", "user-1").Return(nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueProduct,
					domain.AuditActionSoftDelete,
					"prod-1",
				).Return(domain.AuditLog{ID: "log-1"}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name: "transaction failure",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockVariants *mock.MockVariantService,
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
			mockRepo := mock.NewMockProductRepository(ctrl)
			mockVariants := mock.NewMockVariantService(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockVariants, mockTransactions, mockAuditLogs)

			service := product.NewService(mockRepo, mockTransactions, mockVariants, mockAuditLogs)

			// When
			err := service.SoftDelete(ctx, "org-1", "prod-1", "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestService_PermanentDelete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")
	now := time.Now()

	tests := []struct {
		name      string
		setupMock func(
			mockRepo *mock.MockProductRepository,
			mockTransactions *mock.MockTransactionManager,
			mockAuditLogs *mock.MockAuditLogger,
		)
		wantErr error
	}{
		{
			name: "permanently deletes soft-deleted product and logs mutation inside transaction",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1").Return(domain.Product{ID: "prod-1", DeletedAt: &now}, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, "org-1", "prod-1").Return(nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueProduct,
					domain.AuditActionPermanentDelete,
					"prod-1",
				).Return(domain.AuditLog{ID: "log-1"}, nil)
			},
			wantErr: nil,
		},
		{
			name: "rejects permanent delete when product is not soft-deleted",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1").Return(domain.Product{ID: "prod-1", DeletedAt: nil}, nil)
			},
			wantErr: domain.ErrProductNotSoftDeleted,
		},
		{
			name: "product not found",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1").Return(domain.Product{}, domain.ErrProductNotFound)
			},
			wantErr: domain.ErrProductNotFound,
		},
		{
			name: "findAny storage failure",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1").Return(domain.Product{}, storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "permanent delete storage failure",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1").Return(domain.Product{ID: "prod-1", DeletedAt: &now}, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, "org-1", "prod-1").Return(storageErr)
			},
			wantErr: storageErr,
		},
		{
			name: "audit log failure fails transaction",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
				mockTransactions *mock.MockTransactionManager,
				mockAuditLogs *mock.MockAuditLogger,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
				mockRepo.EXPECT().FindAny(ctx, "org-1", "prod-1").Return(domain.Product{ID: "prod-1", DeletedAt: &now}, nil)
				mockRepo.EXPECT().PermanentDelete(ctx, "org-1", "prod-1").Return(nil)
				mockAuditLogs.EXPECT().Record(
					ctx,
					"user-1",
					domain.AuditModuleCatalogueProduct,
					domain.AuditActionPermanentDelete,
					"prod-1",
				).Return(domain.AuditLog{ID: "log-1"}, auditErr)
			},
			wantErr: auditErr,
		},
		{
			name: "transaction failure",
			setupMock: func(
				mockRepo *mock.MockProductRepository,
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
			mockRepo := mock.NewMockProductRepository(ctrl)
			mockTransactions := mock.NewMockTransactionManager(ctrl)
			mockAuditLogs := mock.NewMockAuditLogger(ctrl)
			tc.setupMock(mockRepo, mockTransactions, mockAuditLogs)

			service := product.NewService(mockRepo, mockTransactions, nil, mockAuditLogs)

			// When
			err := service.PermanentDelete(ctx, "org-1", "prod-1", "user-1")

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
			repo := mock.NewMockProductRepository(ctrl)
			tx := mock.NewMockTransactionManager(ctrl)
			variants := mock.NewMockVariantService(ctrl)
			svc := product.NewService(repo, tx, variants, mock.NewMockAuditLogger(ctrl))
			tx.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(runInTransaction)
			var err error
			if operation == "soft" {
				repo.EXPECT().SoftDelete(ctx, "org", "product").Return(nil)
				variants.EXPECT().SoftDeleteByProduct(ctx, "org", "product", "actor").Return(domain.ErrStockConflict)
				err = svc.SoftDelete(ctx, "org", "product", "actor")
			} else {
				now := time.Now()
				repo.EXPECT().FindAny(ctx, "org", "product").Return(domain.Product{DeletedAt: &now}, nil)
				repo.EXPECT().PermanentDelete(ctx, "org", "product").Return(domain.ErrStockConflict)
				err = svc.PermanentDelete(ctx, "org", "product", "actor")
			}
			require.ErrorIs(t, err, domain.ErrStockConflict)
		})
	}
}

func runInTransaction(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }
