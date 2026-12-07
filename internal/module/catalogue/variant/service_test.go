package variant

import (
	"context"
	"errors"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/variant/mock"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	for _, tt := range []struct {
		name           string
		input          domain.ProductVariant
		transactionErr error
		expectedArg    domain.ProductVariant
		repoResult     domain.ProductVariant
		repoErr        error
		callAudit      bool
		auditErr       error
		wantErr        error
	}{
		{
			name: "creates variant with explicit status and currency and logs mutation inside transaction",
			input: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Price:          15000,
				Currency:       "IDR",
				Stock:          10,
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusInactive,
				CreatedBy:      "user-1",
			},
			expectedArg: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Price:          15000,
				Currency:       "IDR",
				Stock:          10,
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusInactive,
				CreatedBy:      "user-1",
			},
			repoResult: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Price:          15000,
				Currency:       "IDR",
				Stock:          10,
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusInactive,
				CreatedBy:      "user-1",
			},
			callAudit: true,
		},
		{
			name: "defaults status to active and currency to IDR and logs mutation inside transaction",
			input: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				Price:          10000,
				Stock:          5,
				SKU:            "coffee-regular",
				CreatedBy:      "user-1",
			},
			expectedArg: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				Price:          10000,
				Currency:       domain.DefaultCurrency,
				Stock:          5,
				SKU:            "coffee-regular",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      "user-1",
			},
			repoResult: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				Price:          10000,
				Currency:       domain.DefaultCurrency,
				Stock:          5,
				SKU:            "coffee-regular",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      "user-1",
			},
			callAudit: true,
		},
		{
			name: "sku conflict does not log mutation",
			input: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				SKU:            "coffee-regular",
				CreatedBy:      "user-1",
			},
			expectedArg: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				Currency:       domain.DefaultCurrency,
				SKU:            "coffee-regular",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      "user-1",
			},
			repoErr: domain.ErrProductVariantSKUConflict,
			wantErr: domain.ErrProductVariantSKUConflict,
		},
		{
			name: "product not found does not log mutation",
			input: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-missing",
				Name:           "Regular",
				SKU:            "coffee-regular",
				CreatedBy:      "user-1",
			},
			expectedArg: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-missing",
				Name:           "Regular",
				Currency:       domain.DefaultCurrency,
				SKU:            "coffee-regular",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      "user-1",
			},
			repoErr: domain.ErrProductNotFound,
			wantErr: domain.ErrProductNotFound,
		},
		{
			name: "storage failure does not log mutation",
			input: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				SKU:            "coffee-regular",
				CreatedBy:      "user-1",
			},
			expectedArg: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				Currency:       domain.DefaultCurrency,
				SKU:            "coffee-regular",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      "user-1",
			},
			repoErr: storageErr,
			wantErr: storageErr,
		},
		{
			name: "audit log failure fails transaction",
			input: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				SKU:            "coffee-regular",
				CreatedBy:      "user-1",
			},
			expectedArg: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				Currency:       domain.DefaultCurrency,
				SKU:            "coffee-regular",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      "user-1",
			},
			repoResult: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				Currency:       domain.DefaultCurrency,
				SKU:            "coffee-regular",
				Status:         domain.CatalogueStatusActive,
				CreatedBy:      "user-1",
			},
			callAudit: true,
			auditErr:  auditErr,
			wantErr:   auditErr,
		},
		{
			name: "transaction failure",
			input: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Regular",
				SKU:            "coffee-regular",
				CreatedBy:      "user-1",
			},
			transactionErr: transactionErr,
			wantErr:        transactionErr,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockVariantRepository(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			txCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				txCall.Return(tt.transactionErr)
			} else {
				txCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Create(ctx, tt.expectedArg).Return(tt.repoResult, tt.repoErr)
				if tt.callAudit {
					auditLogs.EXPECT().Record(ctx, tt.input.CreatedBy, domain.AuditModuleCatalogueVariant, domain.AuditActionCreate, "var-1").Return(domain.AuditLog{ID: "log-1"}, tt.auditErr)
				}
			}

			got, err := NewService(repo, transactions, nil, auditLogs).Create(ctx, tt.input)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.ProductVariant{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.repoResult, got)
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

	t.Run("creates default variant with lowercased hyphenated sku and logs mutation inside transaction", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockVariantRepository(ctrl)
		suffixes := mock.NewMockRandomSuffixGenerator(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		created := baseVariant
		created.ID = "var-1"
		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		gomock.InOrder(
			repo.EXPECT().Create(ctx, baseVariant).Return(created, nil),
			auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionCreate, "var-1").Return(domain.AuditLog{ID: "log-1"}, nil),
		)

		got, err := NewService(repo, transactions, suffixes, auditLogs).CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", "")
		require.NoError(t, err)
		require.Equal(t, created, got)
	})

	t.Run("preserves inactive status when passed and logs mutation", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockVariantRepository(ctrl)
		suffixes := mock.NewMockRandomSuffixGenerator(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		expected := baseVariant
		expected.Status = domain.CatalogueStatusInactive
		created := expected
		created.ID = "var-1"
		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		gomock.InOrder(
			repo.EXPECT().Create(ctx, expected).Return(created, nil),
			auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionCreate, "var-1").Return(domain.AuditLog{ID: "log-1"}, nil),
		)

		got, err := NewService(repo, transactions, suffixes, auditLogs).CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusInactive)
		require.NoError(t, err)
		require.Equal(t, created, got)
	})

	t.Run("retries with random suffix on sku conflict and logs mutation once", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockVariantRepository(ctrl)
		suffixes := mock.NewMockRandomSuffixGenerator(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		withSuffix := baseVariant
		withSuffix.SKU = "iced-latte-4821"
		created := withSuffix
		created.ID = "var-2"

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		gomock.InOrder(
			repo.EXPECT().Create(ctx, baseVariant).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict),
			suffixes.EXPECT().Next().Return("4821", nil),
			repo.EXPECT().Create(ctx, withSuffix).Return(created, nil),
			auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionCreate, "var-2").Return(domain.AuditLog{ID: "log-1"}, nil),
		)

		got, err := NewService(repo, transactions, suffixes, auditLogs).CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusActive)
		require.NoError(t, err)
		require.Equal(t, created, got)
	})

	t.Run("returns conflict after max retries exhausted without logging mutation", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockVariantRepository(ctrl)
		suffixes := mock.NewMockRandomSuffixGenerator(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		repo.EXPECT().Create(ctx, baseVariant).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)
		for range 5 {
			suffixes.EXPECT().Next().Return("9999", nil)
			retryVariant := baseVariant
			retryVariant.SKU = "iced-latte-9999"
			repo.EXPECT().Create(ctx, retryVariant).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict)
		}

		got, err := NewService(repo, transactions, suffixes, auditLogs).CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusActive)
		require.ErrorIs(t, err, domain.ErrProductVariantSKUConflict)
		require.Equal(t, domain.ProductVariant{}, got)
	})

	t.Run("returns error when suffix generator fails without logging mutation", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockVariantRepository(ctrl)
		suffixes := mock.NewMockRandomSuffixGenerator(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		gomock.InOrder(
			repo.EXPECT().Create(ctx, baseVariant).Return(domain.ProductVariant{}, domain.ErrProductVariantSKUConflict),
			suffixes.EXPECT().Next().Return("", suffixErr),
		)

		got, err := NewService(repo, transactions, suffixes, auditLogs).CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusActive)
		require.ErrorIs(t, err, suffixErr)
		require.Equal(t, domain.ProductVariant{}, got)
	})

	t.Run("does not retry on non-conflict storage error and does not log mutation", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockVariantRepository(ctrl)
		suffixes := mock.NewMockRandomSuffixGenerator(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		repo.EXPECT().Create(ctx, baseVariant).Return(domain.ProductVariant{}, storageErr)

		got, err := NewService(repo, transactions, suffixes, auditLogs).CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusActive)
		require.ErrorIs(t, err, storageErr)
		require.Equal(t, domain.ProductVariant{}, got)
	})

	t.Run("audit log failure fails transaction", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockVariantRepository(ctrl)
		suffixes := mock.NewMockRandomSuffixGenerator(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		created := baseVariant
		created.ID = "var-1"
		transactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})
		gomock.InOrder(
			repo.EXPECT().Create(ctx, baseVariant).Return(created, nil),
			auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionCreate, "var-1").Return(domain.AuditLog{}, auditErr),
		)

		got, err := NewService(repo, transactions, suffixes, auditLogs).CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusActive)
		require.ErrorIs(t, err, auditErr)
		require.Equal(t, domain.ProductVariant{}, got)
	})

	t.Run("transaction failure", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := mock.NewMockVariantRepository(ctrl)
		suffixes := mock.NewMockRandomSuffixGenerator(ctrl)
		transactions := mock.NewMockTransactionManager(ctrl)
		auditLogs := mock.NewMockAuditLogger(ctrl)

		transactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)

		got, err := NewService(repo, transactions, suffixes, auditLogs).CreateDefault(ctx, "org-1", "prod-1", "Iced Latte", "user-1", domain.CatalogueStatusActive)
		require.ErrorIs(t, err, transactionErr)
		require.Equal(t, domain.ProductVariant{}, got)
	})
}

func TestService_ListByProduct(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	variants := []domain.ProductVariant{{ID: "var-1", ProductID: "prod-1", Name: "Regular", SKU: "regular"}}

	for _, tt := range []struct {
		name    string
		result  []domain.ProductVariant
		repoErr error
		want    []domain.ProductVariant
		wantErr error
	}{
		{name: "returns variants", result: variants, want: variants},
		{name: "returns empty list", result: []domain.ProductVariant{}, want: []domain.ProductVariant{}},
		{name: "storage failure", repoErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockVariantRepository(gomock.NewController(t))
			repo.EXPECT().ListByProduct(ctx, "org-1", "prod-1").Return(tt.result, tt.repoErr)

			got, err := NewService(repo, nil, nil, nil).ListByProduct(ctx, "org-1", "prod-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	v := domain.ProductVariant{ID: "var-1", OrganizationID: "org-1", ProductID: "prod-1", Name: "Regular", SKU: "regular"}

	for _, tt := range []struct {
		name    string
		result  domain.ProductVariant
		repoErr error
		want    domain.ProductVariant
		wantErr error
	}{
		{name: "returns variant", result: v, want: v},
		{name: "not found", repoErr: domain.ErrProductVariantNotFound, wantErr: domain.ErrProductVariantNotFound},
		{name: "storage failure", repoErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockVariantRepository(gomock.NewController(t))
			repo.EXPECT().Find(ctx, "org-1", "prod-1", "var-1").Return(tt.result, tt.repoErr)

			got, err := NewService(repo, nil, nil, nil).Find(ctx, "org-1", "prod-1", "var-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.ProductVariant{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestService_Update(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	for _, tt := range []struct {
		name           string
		input          domain.ProductVariant
		transactionErr error
		expectedArg    domain.ProductVariant
		repoResult     domain.ProductVariant
		repoErr        error
		callAudit      bool
		auditErr       error
		wantErr        error
	}{
		{
			name: "updates variant, defaults currency to IDR, and logs mutation inside transaction",
			input: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large Updated",
				Price:          20000,
				Stock:          8,
				SKU:            "coffee-large-v2",
				Status:         domain.CatalogueStatusInactive,
			},
			expectedArg: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large Updated",
				Price:          20000,
				Currency:       domain.DefaultCurrency,
				Stock:          8,
				SKU:            "coffee-large-v2",
				Status:         domain.CatalogueStatusInactive,
			},
			repoResult: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large Updated",
				Price:          20000,
				Currency:       domain.DefaultCurrency,
				Stock:          8,
				SKU:            "coffee-large-v2",
				Status:         domain.CatalogueStatusInactive,
			},
			callAudit: true,
		},
		{
			name: "not found",
			input: domain.ProductVariant{
				ID:             "var-missing",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusActive,
			},
			expectedArg: domain.ProductVariant{
				ID:             "var-missing",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusActive,
			},
			repoErr: domain.ErrProductVariantNotFound,
			wantErr: domain.ErrProductVariantNotFound,
		},
		{
			name: "sku conflict",
			input: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "taken-sku",
				Status:         domain.CatalogueStatusActive,
			},
			expectedArg: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "taken-sku",
				Status:         domain.CatalogueStatusActive,
			},
			repoErr: domain.ErrProductVariantSKUConflict,
			wantErr: domain.ErrProductVariantSKUConflict,
		},
		{
			name: "storage failure",
			input: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusActive,
			},
			expectedArg: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusActive,
			},
			repoErr: storageErr,
			wantErr: storageErr,
		},
		{
			name: "audit log failure fails transaction",
			input: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusActive,
			},
			expectedArg: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusActive,
			},
			repoResult: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusActive,
			},
			callAudit: true,
			auditErr:  auditErr,
			wantErr:   auditErr,
		},
		{
			name: "transaction failure",
			input: domain.ProductVariant{
				ID:             "var-1",
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Currency:       "IDR",
				SKU:            "coffee-large",
				Status:         domain.CatalogueStatusActive,
			},
			transactionErr: transactionErr,
			wantErr:        transactionErr,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockVariantRepository(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			txCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				txCall.Return(tt.transactionErr)
			} else {
				txCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().Update(ctx, tt.expectedArg).Return(tt.repoResult, tt.repoErr)
				if tt.callAudit {
					auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionUpdate, "var-1").Return(domain.AuditLog{ID: "log-1"}, tt.auditErr)
				}
			}

			got, err := NewService(repo, transactions, nil, auditLogs).Update(ctx, tt.input, "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.ProductVariant{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.repoResult, got)
		})
	}
}

func TestService_SoftDelete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	for _, tt := range []struct {
		name           string
		transactionErr error
		repoErr        error
		callAudit      bool
		auditErr       error
		wantErr        error
	}{
		{name: "soft deletes variant and logs mutation inside transaction", callAudit: true},
		{name: "not found", repoErr: domain.ErrProductVariantNotFound, wantErr: domain.ErrProductVariantNotFound},
		{name: "storage failure", repoErr: storageErr, wantErr: storageErr},
		{name: "audit log failure fails transaction", callAudit: true, auditErr: auditErr, wantErr: auditErr},
		{name: "transaction failure", transactionErr: transactionErr, wantErr: transactionErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockVariantRepository(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			txCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				txCall.Return(tt.transactionErr)
			} else {
				txCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().SoftDelete(ctx, "org-1", "prod-1", "var-1").Return(tt.repoErr)
				if tt.callAudit {
					auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionSoftDelete, "var-1").Return(domain.AuditLog{ID: "log-1"}, tt.auditErr)
				}
			}

			err := NewService(repo, transactions, nil, auditLogs).SoftDelete(ctx, "org-1", "prod-1", "var-1", "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestService_SoftDeleteByProduct(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")

	for _, tt := range []struct {
		name           string
		transactionErr error
		deletedIDs     []string
		repoErr        error
		auditErrAt     int
		auditErr       error
		wantErr        error
	}{
		{name: "soft deletes multiple variants by product and logs each mutation inside transaction", deletedIDs: []string{"var-1", "var-2"}, auditErrAt: -1},
		{name: "soft deletes zero variants without logging mutations", deletedIDs: []string{}, auditErrAt: -1},
		{name: "storage failure", repoErr: storageErr, auditErrAt: -1, wantErr: storageErr},
		{name: "audit log failure fails transaction", deletedIDs: []string{"var-1", "var-2"}, auditErrAt: 0, auditErr: auditErr, wantErr: auditErr},
		{name: "transaction failure", transactionErr: transactionErr, auditErrAt: -1, wantErr: transactionErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockVariantRepository(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			txCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				txCall.Return(tt.transactionErr)
			} else {
				txCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().SoftDeleteByProduct(ctx, "org-1", "prod-1").Return(tt.deletedIDs, tt.repoErr)
				for i, id := range tt.deletedIDs {
					if tt.auditErrAt == i {
						auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionSoftDelete, id).Return(domain.AuditLog{}, tt.auditErr)
						break
					}
					auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionSoftDelete, id).Return(domain.AuditLog{ID: "log-1"}, nil)
				}
			}

			err := NewService(repo, transactions, nil, auditLogs).SoftDeleteByProduct(ctx, "org-1", "prod-1", "user-1")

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
	storageErr := errors.New("variant storage failed")
	transactionErr := errors.New("transaction failed")
	auditErr := errors.New("audit log failed")
	now := time.Now()

	for _, tt := range []struct {
		name           string
		transactionErr error
		found          domain.ProductVariant
		findErr        error
		callDelete     bool
		deleteErr      error
		callAudit      bool
		auditErr       error
		wantErr        error
	}{
		{
			name:       "permanently deletes soft-deleted variant and logs mutation inside transaction",
			found:      domain.ProductVariant{ID: "var-1", DeletedAt: &now},
			callDelete: true,
			callAudit:  true,
		},
		{
			name:    "rejects permanent delete when variant is not soft-deleted",
			found:   domain.ProductVariant{ID: "var-1", DeletedAt: nil},
			wantErr: domain.ErrProductVariantNotSoftDeleted,
		},
		{
			name:    "variant not found",
			findErr: domain.ErrProductVariantNotFound,
			wantErr: domain.ErrProductVariantNotFound,
		},
		{
			name:    "findAny storage failure",
			findErr: storageErr,
			wantErr: storageErr,
		},
		{
			name:       "permanent delete storage failure",
			found:      domain.ProductVariant{ID: "var-1", DeletedAt: &now},
			callDelete: true,
			deleteErr:  storageErr,
			wantErr:    storageErr,
		},
		{
			name:       "audit log failure fails transaction",
			found:      domain.ProductVariant{ID: "var-1", DeletedAt: &now},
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
			repo := mock.NewMockVariantRepository(ctrl)
			transactions := mock.NewMockTransactionManager(ctrl)
			auditLogs := mock.NewMockAuditLogger(ctrl)

			txCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				txCall.Return(tt.transactionErr)
			} else {
				txCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repo.EXPECT().FindAny(ctx, "org-1", "prod-1", "var-1").Return(tt.found, tt.findErr)
				if tt.callDelete {
					repo.EXPECT().PermanentDelete(ctx, "org-1", "prod-1", "var-1").Return(tt.deleteErr)
				}
				if tt.callAudit {
					auditLogs.EXPECT().Record(ctx, "user-1", domain.AuditModuleCatalogueVariant, domain.AuditActionPermanentDelete, "var-1").Return(domain.AuditLog{ID: "log-1"}, tt.auditErr)
				}
			}

			err := NewService(repo, transactions, nil, auditLogs).PermanentDelete(ctx, "org-1", "prod-1", "var-1", "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
