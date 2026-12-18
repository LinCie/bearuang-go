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

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("product storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	t.Run("creates product with default variant and logs mutation inside transaction", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockProductRepository(ctrl)
		variants := mock.NewMockVariantService(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		input := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Iced Latte", Description: "Smooth and creamy"}
		expectedProduct := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Iced Latte", Description: "Smooth and creamy", Status: domain.CatalogueStatusActive}
		createdProduct := expectedProduct
		createdProduct.ID = "prod-1"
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

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		gomock.InOrder(
			repo.EXPECT().Create(ctx, expectedProduct).Return(createdProduct, nil),
			variants.EXPECT().CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusActive).Return(defaultVariant, nil),
			auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueProduct, domain.AuditActionCreate, "prod-1").Return(domain.AuditLog{ID: "log-1"}, nil),
		)

		got, err := product.NewService(repo, transactions, variants, auditLogs).Create(ctx, input, nil)
		require.NoError(t, err)
		createdProduct.Variants = []domain.ProductVariant{defaultVariant}
		require.Equal(t, createdProduct, got)
	})

	t.Run("creates product with explicit variants and logs mutation inside transaction", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockProductRepository(ctrl)
		variants := mock.NewMockVariantService(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		input := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee", Status: domain.CatalogueStatusInactive}
		createdProduct := input
		createdProduct.ID = "prod-1"

		inputVariants := []domain.ProductVariant{
			{Name: "Hot", Price: 12000, Stock: 5, SKU: "coffee-hot"},
			{Name: "Iced", Price: 15000, Stock: 3, SKU: "coffee-iced", Status: domain.CatalogueStatusInactive},
		}
		expectedV1 := domain.ProductVariant{OrganizationID: "org-1", ProductID: "prod-1", Name: "Hot", Price: 12000, Stock: 5, SKU: "coffee-hot", CreatedBy: "user-1"}
		expectedV2 := domain.ProductVariant{OrganizationID: "org-1", ProductID: "prod-1", Name: "Iced", Price: 15000, Stock: 3, SKU: "coffee-iced", Status: domain.CatalogueStatusInactive, CreatedBy: "user-1"}
		createdV1 := expectedV1
		createdV1.ID = "var-1"
		createdV1.Currency = domain.DefaultCurrency
		createdV1.Status = domain.CatalogueStatusActive
		createdV2 := expectedV2
		createdV2.ID = "var-2"
		createdV2.Currency = domain.DefaultCurrency

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		gomock.InOrder(
			repo.EXPECT().Create(ctx, input).Return(createdProduct, nil),
			variants.EXPECT().Create(ctx, expectedV1).Return(createdV1, nil),
			variants.EXPECT().Create(ctx, expectedV2).Return(createdV2, nil),
			auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueProduct, domain.AuditActionCreate, "prod-1").Return(domain.AuditLog{ID: "log-1"}, nil),
		)

		got, err := product.NewService(repo, transactions, variants, auditLogs).Create(ctx, input, inputVariants)
		require.NoError(t, err)
		createdProduct.Variants = []domain.ProductVariant{createdV1, createdV2}
		require.Equal(t, createdProduct, got)
	})

	t.Run("product creation fails without logging mutation", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockProductRepository(ctrl)
		variants := mock.NewMockVariantService(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		input := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee", Status: domain.CatalogueStatusActive}
		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		repo.EXPECT().Create(ctx, input).Return(domain.Product{}, storageErr)

		got, err := product.NewService(repo, transactions, variants, auditLogs).Create(ctx, input, nil)
		require.ErrorIs(t, err, storageErr)
		require.Equal(t, domain.Product{}, got)
	})

	t.Run("explicit variant sku conflict fails transaction without logging mutation", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockProductRepository(ctrl)
		variants := mock.NewMockVariantService(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		input := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee", Status: domain.CatalogueStatusActive}
		createdProduct := input
		createdProduct.ID = "prod-1"

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		repo.EXPECT().Create(ctx, input).Return(createdProduct, nil)
		variants.EXPECT().Create(ctx, domain.ProductVariant{
			OrganizationID: "org-1",
			ProductID:      "prod-1",
			Name:           "Hot",
			SKU:            "dup-sku",
			CreatedBy:      "user-1",
		}).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)

		got, err := product.NewService(repo, transactions, variants, auditLogs).Create(ctx, input, []domain.ProductVariant{{Name: "Hot", SKU: "dup-sku"}})
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)
		require.Equal(t, domain.Product{}, got)
	})

	t.Run("default variant creation fails without logging mutation", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockProductRepository(ctrl)
		variants := mock.NewMockVariantService(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		input := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee", Status: domain.CatalogueStatusActive}
		createdProduct := input
		createdProduct.ID = "prod-1"

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		repo.EXPECT().Create(ctx, input).Return(createdProduct, nil)
		variants.EXPECT().CreateDefault(ctx, "org-1", "prod-1", "Coffee", "user-1", domain.CatalogueStatusActive).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)

		got, err := product.NewService(repo, transactions, variants, auditLogs).Create(ctx, input, nil)
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)
		require.Equal(t, domain.Product{}, got)
	})

	t.Run("audit log failure fails transaction on create", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockProductRepository(ctrl)
		variants := mock.NewMockVariantService(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		input := domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee", Status: domain.CatalogueStatusActive}
		createdProduct := input
		createdProduct.ID = "prod-1"

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		gomock.InOrder(
			repo.EXPECT().Create(ctx, input).Return(createdProduct, nil),
			variants.EXPECT().CreateDefault(ctx, "org-1", "prod-1", "Coffee", "user-1", domain.CatalogueStatusActive).Return(domain.ProductVariant{ID: "var-1"}, nil),
			auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueProduct, domain.AuditActionCreate, "prod-1").Return(domain.AuditLog{}, auditErr),
		)

		got, err := product.NewService(repo, transactions, variants, auditLogs).Create(ctx, input, nil)
		require.ErrorIs(t, err, auditErr)
		require.Equal(t, domain.Product{}, got)
	})

	t.Run("transaction fails", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockProductRepository(ctrl)
		variants := mock.NewMockVariantService(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)

		got, err := product.NewService(repo, transactions, variants, auditLogs).Create(ctx, domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee"}, nil)
		require.ErrorIs(t, err, transactionErr)
		require.Equal(t, domain.Product{}, got)
	})
}

func TestService_List(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("product storage failed")
	products := []domain.Product{{ID: "prod-1", OrganizationID: "org-1", Name: "Coffee", Status: domain.CatalogueStatusActive}}

	for _, tt := range []struct {
		name       string
		result     pagination.Result[domain.Product]
		repoErr    error
		wantErr    error
		categoryID string
	}{
		{name: "returns products", categoryID: "01912345-1234-7123-8123-123456789abc", result: pagination.Result[domain.Product]{Data: products, Total: 11}},
		{name: "returns empty list", result: pagination.Result[domain.Product]{Data: []domain.Product{}, Total: 4}},
		{name: "storage failure", repoErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockProductRepository(gomock.NewController(t))
			params := product.ListParams{Params: pagination.Params{Limit: 5, Offset: 10, Search: "coffee"}}
			params.CategoryID = tt.categoryID
			repo.EXPECT().List(ctx, "org-1", params).Return(tt.result, tt.repoErr)

			got, err := product.NewService(repo, nil, nil, nil).List(ctx, "org-1", params)
			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, tt.result, got)
		})
	}
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("storage failed")
	p := domain.Product{ID: "prod-1", OrganizationID: "org-1", Name: "Coffee", Status: domain.CatalogueStatusActive}
	vs := []domain.ProductVariant{{ID: "var-1", ProductID: "prod-1", Name: "Regular", SKU: "coffee"}}

	for _, tt := range []struct {
		name         string
		product      domain.Product
		productErr   error
		callVariants bool
		variants     []domain.ProductVariant
		variantsErr  error
		wantErr      error
	}{
		{name: "returns product with variants", product: p, callVariants: true, variants: vs},
		{name: "product not found", productErr: domain.ErrProductNotFound, wantErr: domain.ErrProductNotFound},
		{name: "product storage failure", productErr: storageErr, wantErr: storageErr},
		{name: "variants list failure", product: p, callVariants: true, variantsErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockProductRepository(ctrl)
			variants := mock.NewMockVariantService(ctrl)

			repo.EXPECT().Find(ctx, "org-1", "prod-1").Return(tt.product, tt.productErr)
			if tt.callVariants {
				variants.EXPECT().ListByProduct(ctx, "org-1", "prod-1").Return(tt.variants, tt.variantsErr)
			}

			got, err := product.NewService(repo, nil, variants, nil).Find(ctx, "org-1", "prod-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.Product{}, got)
				return
			}
			require.NoError(t, err)
			expected := p
			expected.Variants = vs
			require.Equal(t, expected, got)
		})
	}
}

func TestService_Update(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("product storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")
	p := domain.Product{ID: "prod-1", OrganizationID: "org-1", Name: "Coffee Updated", Description: "Newly updated description", Status: domain.CatalogueStatusInactive}

	for _, tt := range []struct {
		name           string
		transactionErr error
		result         domain.Product
		repoErr        error
		callAudit      bool
		auditErr       error
		wantErr        error
	}{
		{name: "updates product and logs mutation inside transaction", result: p, callAudit: true},
		{name: "not found", repoErr: domain.ErrProductNotFound, wantErr: domain.ErrProductNotFound},
		{name: "storage failure", repoErr: storageErr, wantErr: storageErr},
		{name: "audit log failure fails transaction", result: p, callAudit: true, auditErr: auditErr, wantErr: auditErr},
		{name: "transaction failure", transactionErr: transactionErr, wantErr: transactionErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockProductRepository(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			txCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				txCall.Return(tt.transactionErr)
			} else {
				txCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Update(ctx, p).Return(tt.result, tt.repoErr)
				if tt.callAudit {
					auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueProduct, domain.AuditActionUpdate, "prod-1").Return(domain.AuditLog{ID: "log-1"}, tt.auditErr)
				}
			}

			got, err := product.NewService(repo, transactions, nil, auditLogs).Update(ctx, p, "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.Product{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, p, got)
		})
	}
}

func TestService_SoftDelete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	for _, tt := range []struct {
		name           string
		transactionErr error
		productErr     error
		callVariants   bool
		variantsErr    error
		callAudit      bool
		auditErr       error
		wantErr        error
	}{
		{name: "soft deletes product, its variants, and logs mutation inside transaction", callVariants: true, callAudit: true},
		{name: "product not found", productErr: domain.ErrProductNotFound, wantErr: domain.ErrProductNotFound},
		{name: "variants soft delete failure", callVariants: true, variantsErr: storageErr, wantErr: storageErr},
		{name: "audit log failure fails transaction", callVariants: true, callAudit: true, auditErr: auditErr, wantErr: auditErr},
		{name: "transaction failure", transactionErr: transactionErr, wantErr: transactionErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockProductRepository(ctrl)
			variants := mock.NewMockVariantService(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			txCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				txCall.Return(tt.transactionErr)
			} else {
				txCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().SoftDelete(ctx, "org-1", "prod-1").Return(tt.productErr)
				if tt.callVariants {
					variants.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1", "user-1").Return(tt.variantsErr)
				}
				if tt.callAudit {
					auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueProduct, domain.AuditActionSoftDelete, "prod-1").Return(domain.AuditLog{ID: "log-1"}, tt.auditErr)
				}
			}

			err := product.NewService(repo, transactions, variants, auditLogs).SoftDelete(ctx, "org-1", "prod-1", "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestService_PermanentDelete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")
	now := time.Now()

	for _, tt := range []struct {
		name           string
		transactionErr error
		found          domain.Product
		findErr        error
		callDelete     bool
		deleteErr      error
		callAudit      bool
		auditErr       error
		wantErr        error
	}{
		{
			name:       "permanently deletes soft-deleted product and logs mutation inside transaction",
			found:      domain.Product{ID: "prod-1", DeletedAt: &now},
			callDelete: true,
			callAudit:  true,
		},
		{
			name:    "rejects permanent delete when product is not soft-deleted",
			found:   domain.Product{ID: "prod-1", DeletedAt: nil},
			wantErr: domain.ErrProductNotSoftDeleted,
		},
		{
			name:    "product not found",
			findErr: domain.ErrProductNotFound,
			wantErr: domain.ErrProductNotFound,
		},
		{
			name:    "findAny storage failure",
			findErr: storageErr,
			wantErr: storageErr,
		},
		{
			name:       "permanent delete storage failure",
			found:      domain.Product{ID: "prod-1", DeletedAt: &now},
			callDelete: true,
			deleteErr:  storageErr,
			wantErr:    storageErr,
		},
		{
			name:       "audit log failure fails transaction",
			found:      domain.Product{ID: "prod-1", DeletedAt: &now},
			callDelete: true,
			callAudit:  true,
			auditErr:   auditErr,
			wantErr:    auditErr,
		},
		{
			name:           "transaction failure",
			transactionErr: transactionErr,
			wantErr:        transactionErr,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockProductRepository(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			txCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				txCall.Return(tt.transactionErr)
			} else {
				txCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().FindAny(ctx, "org-1", "prod-1").Return(tt.found, tt.findErr)
				if tt.callDelete {
					repo.EXPECT().PermanentDelete(ctx, "org-1", "prod-1").Return(tt.deleteErr)
				}
				if tt.callAudit {
					auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueProduct, domain.AuditActionPermanentDelete, "prod-1").Return(domain.AuditLog{ID: "log-1"}, tt.auditErr)
				}
			}

			err := product.NewService(repo, transactions, nil, auditLogs).PermanentDelete(ctx, "org-1", "prod-1", "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
