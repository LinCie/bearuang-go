package product

import (
	"context"

	"bearuang/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockProductRepository,variantService=MockVariantService,transactionManager=MockTransactionManager

type repository interface {
	Create(ctx context.Context, product domain.Product) (domain.Product, error)
	List(ctx context.Context, organizationID string) ([]domain.Product, error)
	Find(ctx context.Context, organizationID, productID string) (domain.Product, error)
	FindAny(ctx context.Context, organizationID, productID string) (domain.Product, error)
	Update(ctx context.Context, product domain.Product) (domain.Product, error)
	SoftDelete(ctx context.Context, organizationID, productID string) error
	PermanentDelete(ctx context.Context, organizationID, productID string) error
}

type variantService interface {
	Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error)
	CreateDefault(ctx context.Context, organizationID, productID, productName, createdBy string, status domain.CatalogueStatus) (domain.ProductVariant, error)
	ListByProduct(ctx context.Context, organizationID, productID string) ([]domain.ProductVariant, error)
	SoftDeleteByProduct(ctx context.Context, organizationID, productID string) error
}

type transactionManager interface {
	InTransaction(ctx context.Context, fn func(context.Context) error) error
}

type service struct {
	repository   repository
	variants     variantService
	transactions transactionManager
}

func NewService(repository repository, variants variantService, transactions transactionManager) *service {
	return &service{
		repository:   repository,
		variants:     variants,
		transactions: transactions,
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
			return nil
		}

		created.Variants = make([]domain.ProductVariant, 0, len(variants))
		for _, v := range variants {
			v.OrganizationID = created.OrganizationID
			v.ProductID = created.ID
			v.CreatedBy = created.CreatedBy
			createdVariant, err := s.variants.Create(ctx, v)
			if err != nil {
				return err
			}
			created.Variants = append(created.Variants, createdVariant)
		}
		return nil
	})
	if err != nil {
		return domain.Product{}, err
	}
	return created, nil
}

func (s *service) List(ctx context.Context, organizationID string) ([]domain.Product, error) {
	return s.repository.List(ctx, organizationID)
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

func (s *service) Update(ctx context.Context, product domain.Product) (domain.Product, error) {
	return s.repository.Update(ctx, product)
}

func (s *service) SoftDelete(ctx context.Context, organizationID, productID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		if err := s.repository.SoftDelete(ctx, organizationID, productID); err != nil {
			return err
		}
		return s.variants.SoftDeleteByProduct(ctx, organizationID, productID)
	})
}

func (s *service) PermanentDelete(ctx context.Context, organizationID, productID string) error {
	found, err := s.repository.FindAny(ctx, organizationID, productID)
	if err != nil {
		return err
	}
	if found.DeletedAt == nil {
		return domain.ErrProductNotSoftDeleted
	}
	return s.repository.PermanentDelete(ctx, organizationID, productID)
}
