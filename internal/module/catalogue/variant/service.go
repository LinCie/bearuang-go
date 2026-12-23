package variant

import (
	"context"
	"errors"
	"strings"

	"bearuang/internal/domain"
	"bearuang/internal/pagination"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockVariantRepository,randomSuffixGenerator=MockRandomSuffixGenerator,transactionManager=MockTransactionManager,auditLogger=MockAuditLogger

type repository interface {
	ListByProductPaginated(ctx context.Context, organizationID, productID string, params pagination.Params) (pagination.Result[domain.ProductVariant], error)
	Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error)
	ListByProduct(ctx context.Context, organizationID, productID string) ([]domain.ProductVariant, error)
	Find(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error)
	FindAny(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error)
	Update(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error)
	SoftDelete(ctx context.Context, organizationID, productID, variantID string) error
	SoftDeleteByProduct(ctx context.Context, organizationID, productID string) ([]string, error)
	PermanentDelete(ctx context.Context, organizationID, productID, variantID string) error
}

type transactionManager interface {
	InTransaction(ctx context.Context, fn func(context.Context) error) error
}

type randomSuffixGenerator interface {
	Next() (string, error)
}

type auditLogger interface {
	Record(ctx context.Context, actorID string, module domain.AuditModule, action domain.AuditAction, entityID string) (domain.AuditLog, error)
}

type service struct {
	repository   repository
	transactions transactionManager
	suffixes     randomSuffixGenerator
	auditLogs    auditLogger
}

func NewService(repository repository, transactions transactionManager, suffixes randomSuffixGenerator, auditLogs auditLogger) *service {
	return &service{
		repository:   repository,
		transactions: transactions,
		suffixes:     suffixes,
		auditLogs:    auditLogs,
	}
}

func (s *service) Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error) {
	if variant.Currency == "" {
		variant.Currency = domain.DefaultCurrency
	}
	if variant.Status == "" {
		variant.Status = domain.CatalogueStatusActive
	}
	variant.Stock = 0

	var created domain.ProductVariant
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		created, err = s.repository.Create(ctx, variant)
		if err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, variant.CreatedBy, domain.AuditModuleCatalogueVariant, domain.AuditActionCreate, created.ID)
		return err
	})
	if err != nil {
		return domain.ProductVariant{}, err
	}
	return created, nil
}

func (s *service) CreateDefault(ctx context.Context, organizationID, productID, productName, createdBy string, status domain.CatalogueStatus) (domain.ProductVariant, error) {
	if status == "" {
		status = domain.CatalogueStatusActive
	}

	baseSKU := formatDefaultSKU(productName)
	v := domain.ProductVariant{
		OrganizationID: organizationID,
		ProductID:      productID,
		Name:           productName,
		Price:          0,
		Currency:       domain.DefaultCurrency,
		Stock:          0,
		SKU:            baseSKU,
		Status:         status,
		CreatedBy:      createdBy,
	}

	var created domain.ProductVariant
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		created, err = s.createDefaultWithRetries(ctx, v, baseSKU)
		if err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, createdBy, domain.AuditModuleCatalogueVariant, domain.AuditActionCreate, created.ID)
		return err
	})
	if err != nil {
		return domain.ProductVariant{}, err
	}
	return created, nil
}

func (s *service) createDefaultWithRetries(ctx context.Context, v domain.ProductVariant, baseSKU string) (domain.ProductVariant, error) {
	created, err := s.repository.Create(ctx, v)
	if !errors.Is(err, domain.ErrProductVariantSKUConflict) {
		return created, err
	}

	for range maxDefaultSKURetries {
		suffix, suffixErr := s.suffixes.Next()
		if suffixErr != nil {
			return domain.ProductVariant{}, suffixErr
		}
		v.SKU = baseSKU + "-" + suffix
		created, err = s.repository.Create(ctx, v)
		if !errors.Is(err, domain.ErrProductVariantSKUConflict) {
			return created, err
		}
	}

	return domain.ProductVariant{}, domain.ErrProductVariantSKUConflict
}

func (s *service) ListByProductPaginated(ctx context.Context, organizationID, productID string, params pagination.Params) (pagination.Result[domain.ProductVariant], error) {
	return s.repository.ListByProductPaginated(ctx, organizationID, productID, params)
}

func (s *service) ListByProduct(ctx context.Context, organizationID, productID string) ([]domain.ProductVariant, error) {
	return s.repository.ListByProduct(ctx, organizationID, productID)
}

func (s *service) Find(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error) {
	return s.repository.Find(ctx, organizationID, productID, variantID)
}

func (s *service) Update(ctx context.Context, variant domain.ProductVariant, actorID string) (domain.ProductVariant, error) {
	if variant.Currency == "" {
		variant.Currency = domain.DefaultCurrency
	}

	var updated domain.ProductVariant
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		updated, err = s.repository.Update(ctx, variant)
		if err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, actorID, domain.AuditModuleCatalogueVariant, domain.AuditActionUpdate, updated.ID)
		return err
	})
	if err != nil {
		return domain.ProductVariant{}, err
	}
	return updated, nil
}

func (s *service) SoftDelete(ctx context.Context, organizationID, productID, variantID, actorID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		if err := s.repository.SoftDelete(ctx, organizationID, productID, variantID); err != nil {
			return err
		}
		_, err := s.auditLogs.Record(ctx, actorID, domain.AuditModuleCatalogueVariant, domain.AuditActionSoftDelete, variantID)
		return err
	})
}

func (s *service) SoftDeleteByProduct(ctx context.Context, organizationID, productID, actorID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		deletedIDs, err := s.repository.SoftDeleteByProduct(ctx, organizationID, productID)
		if err != nil {
			return err
		}
		for _, id := range deletedIDs {
			if _, err := s.auditLogs.Record(ctx, actorID, domain.AuditModuleCatalogueVariant, domain.AuditActionSoftDelete, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *service) PermanentDelete(ctx context.Context, organizationID, productID, variantID, actorID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		found, err := s.repository.FindAny(ctx, organizationID, productID, variantID)
		if err != nil {
			return err
		}
		if found.DeletedAt == nil {
			return domain.ErrProductVariantNotSoftDeleted
		}
		if err := s.repository.PermanentDelete(ctx, organizationID, productID, variantID); err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, actorID, domain.AuditModuleCatalogueVariant, domain.AuditActionPermanentDelete, variantID)
		return err
	})
}

func formatDefaultSKU(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), " ", "-")
}
