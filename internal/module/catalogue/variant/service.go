package variant

import (
	"context"
	"errors"
	"strings"

	"bearuang/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockVariantRepository,randomSuffixGenerator=MockRandomSuffixGenerator

type repository interface {
	Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error)
	ListByProduct(ctx context.Context, organizationID, productID string) ([]domain.ProductVariant, error)
	Find(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error)
	FindAny(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error)
	Update(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error)
	SoftDelete(ctx context.Context, organizationID, productID, variantID string) error
	SoftDeleteByProduct(ctx context.Context, organizationID, productID string) error
	PermanentDelete(ctx context.Context, organizationID, productID, variantID string) error
}

type randomSuffixGenerator interface {
	Next() (string, error)
}

type service struct {
	repository repository
	suffixes   randomSuffixGenerator
}

func NewService(repository repository, suffixes randomSuffixGenerator) *service {
	return &service{repository: repository, suffixes: suffixes}
}

func (s *service) Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error) {
	if variant.Currency == "" {
		variant.Currency = domain.DefaultCurrency
	}
	if variant.Status == "" {
		variant.Status = domain.CatalogueStatusActive
	}
	return s.repository.Create(ctx, variant)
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

func (s *service) ListByProduct(ctx context.Context, organizationID, productID string) ([]domain.ProductVariant, error) {
	return s.repository.ListByProduct(ctx, organizationID, productID)
}

func (s *service) Find(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error) {
	return s.repository.Find(ctx, organizationID, productID, variantID)
}

func (s *service) Update(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error) {
	if variant.Currency == "" {
		variant.Currency = domain.DefaultCurrency
	}
	return s.repository.Update(ctx, variant)
}

func (s *service) SoftDelete(ctx context.Context, organizationID, productID, variantID string) error {
	return s.repository.SoftDelete(ctx, organizationID, productID, variantID)
}

func (s *service) SoftDeleteByProduct(ctx context.Context, organizationID, productID string) error {
	return s.repository.SoftDeleteByProduct(ctx, organizationID, productID)
}

func (s *service) PermanentDelete(ctx context.Context, organizationID, productID, variantID string) error {
	found, err := s.repository.FindAny(ctx, organizationID, productID, variantID)
	if err != nil {
		return err
	}
	if found.DeletedAt == nil {
		return domain.ErrProductVariantNotSoftDeleted
	}
	return s.repository.PermanentDelete(ctx, organizationID, productID, variantID)
}

func formatDefaultSKU(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), " ", "-")
}
