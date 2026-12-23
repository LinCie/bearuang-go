package product

import (
	"context"

	"bearuang/internal/domain"
	"bearuang/internal/pagination"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockProductRepository,variantService=MockVariantService,transactionManager=MockTransactionManager,auditLogger=MockAuditLogger

type ListParams struct {
	pagination.Params
	CategoryID string
}

type repository interface {
	Create(ctx context.Context, product domain.Product) (domain.Product, error)
	List(ctx context.Context, organizationID string, params ListParams) (pagination.Result[domain.Product], error)
	Find(ctx context.Context, organizationID, productID string) (domain.Product, error)
	FindAny(ctx context.Context, organizationID, productID string) (domain.Product, error)
	Update(ctx context.Context, product domain.Product) (domain.Product, error)
	SoftDelete(ctx context.Context, organizationID, productID string) error
	PermanentDelete(ctx context.Context, organizationID, productID string) error
}

type transactionManager interface {
	InTransaction(ctx context.Context, fn func(context.Context) error) error
}

type variantService interface {
	Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error)
	CreateDefault(ctx context.Context, organizationID, productID, productName, createdBy string, status domain.CatalogueStatus) (domain.ProductVariant, error)
	ListByProduct(ctx context.Context, organizationID, productID string) ([]domain.ProductVariant, error)
	SoftDeleteByProduct(ctx context.Context, organizationID, productID, actorID string) error
}

type auditLogger interface {
	Record(ctx context.Context, actorID string, module domain.AuditModule, action domain.AuditAction, entityID string) (domain.AuditLog, error)
}

type service struct {
	repository   repository
	transactions transactionManager
	variants     variantService
	auditLogs    auditLogger
}

func NewService(repository repository, transactions transactionManager, variants variantService, auditLogs auditLogger) *service {
	return &service{
		repository:   repository,
		transactions: transactions,
		variants:     variants,
		auditLogs:    auditLogs,
	}
}

func (s *service) Create(ctx context.Context, product domain.Product, variants []domain.ProductVariant) (domain.Product, error) {
	if product.Status == "" {
		product.Status = domain.CatalogueStatusActive
	}

	var created domain.Product
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		created, err = s.repository.Create(ctx, product)
		if err != nil {
			return err
		}

		if len(variants) == 0 {
			defaultVariant, err := s.variants.CreateDefault(ctx, created.OrganizationID, created.ID, created.Name, created.CreatedBy, created.Status)
			if err != nil {
				return err
			}
			created.Variants = []domain.ProductVariant{defaultVariant}
			_, err = s.auditLogs.Record(ctx, created.CreatedBy, domain.AuditModuleCatalogueProduct, domain.AuditActionCreate, created.ID)
			return err
		}

		created.Variants = make([]domain.ProductVariant, 0, len(variants))
		for _, v := range variants {
			v.OrganizationID = created.OrganizationID
			v.ProductID = created.ID
			v.CreatedBy = created.CreatedBy
			v.Stock = 0
			createdVariant, err := s.variants.Create(ctx, v)
			if err != nil {
				return err
			}
			created.Variants = append(created.Variants, createdVariant)
		}
		_, err = s.auditLogs.Record(ctx, created.CreatedBy, domain.AuditModuleCatalogueProduct, domain.AuditActionCreate, created.ID)
		return err
	})
	if err != nil {
		return domain.Product{}, err
	}
	return created, nil
}

func (s *service) List(ctx context.Context, organizationID string, params ListParams) (pagination.Result[domain.Product], error) {
	return s.repository.List(ctx, organizationID, params)
}

func (s *service) Find(ctx context.Context, organizationID, productID string) (domain.Product, error) {
	product, err := s.repository.Find(ctx, organizationID, productID)
	if err != nil {
		return domain.Product{}, err
	}

	variants, err := s.variants.ListByProduct(ctx, organizationID, productID)
	if err != nil {
		return domain.Product{}, err
	}
	product.Variants = variants
	return product, nil
}

func (s *service) Update(ctx context.Context, product domain.Product, actorID string) (domain.Product, error) {
	var updated domain.Product
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		updated, err = s.repository.Update(ctx, product)
		if err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, actorID, domain.AuditModuleCatalogueProduct, domain.AuditActionUpdate, updated.ID)
		return err
	})
	if err != nil {
		return domain.Product{}, err
	}
	return updated, nil
}

func (s *service) SoftDelete(ctx context.Context, organizationID, productID, actorID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		if err := s.repository.SoftDelete(ctx, organizationID, productID); err != nil {
			return err
		}
		if err := s.variants.SoftDeleteByProduct(ctx, organizationID, productID, actorID); err != nil {
			return err
		}
		_, err := s.auditLogs.Record(ctx, actorID, domain.AuditModuleCatalogueProduct, domain.AuditActionSoftDelete, productID)
		return err
	})
}

func (s *service) PermanentDelete(ctx context.Context, organizationID, productID, actorID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		found, err := s.repository.FindAny(ctx, organizationID, productID)
		if err != nil {
			return err
		}
		if found.DeletedAt == nil {
			return domain.ErrProductNotSoftDeleted
		}
		if err := s.repository.PermanentDelete(ctx, organizationID, productID); err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, actorID, domain.AuditModuleCatalogueProduct, domain.AuditActionPermanentDelete, productID)
		return err
	})
}
