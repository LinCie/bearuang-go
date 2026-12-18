package product

import "bearuang/internal/domain"

type CreateProductVariantRequest struct {
	Name        string                 `json:"name" validate:"required"`
	Description *string                `json:"description"`
	Price       int64                  `json:"price" validate:"gte=0"`
	Currency    string                 `json:"currency" validate:"omitempty"`
	Stock       int                    `json:"stock" validate:"gte=0"`
	SKU         string                 `json:"sku" validate:"required"`
	Status      domain.CatalogueStatus `json:"status" validate:"omitempty,oneof=active inactive"`
}

func (r CreateProductVariantRequest) ToDomain() domain.ProductVariant {
	return domain.ProductVariant{
		Name:        r.Name,
		Description: r.Description,
		Price:       r.Price,
		Currency:    r.Currency,
		Stock:       r.Stock,
		SKU:         r.SKU,
		Status:      r.Status,
	}
}

type CreateProductRequest struct {
	Name        string                        `json:"name" validate:"required"`
	Description string                        `json:"description" validate:"required"`
	Status      domain.CatalogueStatus        `json:"status" validate:"omitempty,oneof=active inactive"`
	Variants    []CreateProductVariantRequest `json:"variants" validate:"omitempty,dive"`
}

func (r CreateProductRequest) ToDomain() (domain.Product, []domain.ProductVariant) {
	product := domain.Product{
		Name:        r.Name,
		Description: r.Description,
		Status:      r.Status,
	}
	var variants []domain.ProductVariant
	for _, variant := range r.Variants {
		variants = append(variants, variant.ToDomain())
	}
	return product, variants
}

type UpdateProductRequest struct {
	Name        string                 `json:"name" validate:"required"`
	Description string                 `json:"description" validate:"required"`
	Status      domain.CatalogueStatus `json:"status" validate:"required,oneof=active inactive"`
}

func (r UpdateProductRequest) ToDomain() domain.Product {
	return domain.Product{
		Name:        r.Name,
		Description: r.Description,
		Status:      r.Status,
	}
}

type ProductVariantResponse struct {
	ID          string                 `json:"id"`
	ProductID   string                 `json:"product_id"`
	Name        string                 `json:"name"`
	Description *string                `json:"description"`
	Price       int64                  `json:"price"`
	Currency    string                 `json:"currency"`
	Stock       int                    `json:"stock"`
	SKU         string                 `json:"sku"`
	Status      domain.CatalogueStatus `json:"status"`
	CreatedBy   string                 `json:"created_by"`
}

func ToProductVariantResponse(v domain.ProductVariant) ProductVariantResponse {
	return ProductVariantResponse{
		ID:          v.ID,
		ProductID:   v.ProductID,
		Name:        v.Name,
		Description: v.Description,
		Price:       v.Price,
		Currency:    v.Currency,
		Stock:       v.Stock,
		SKU:         v.SKU,
		Status:      v.Status,
		CreatedBy:   v.CreatedBy,
	}
}

type ProductResponse struct {
	ID             string                   `json:"id"`
	OrganizationID string                   `json:"organization_id"`
	Name           string                   `json:"name"`
	Description    string                   `json:"description"`
	Status         domain.CatalogueStatus   `json:"status"`
	CreatedBy      string                   `json:"created_by"`
	Variants       []ProductVariantResponse `json:"variants,omitempty"`
}

func ToResponse(p domain.Product) ProductResponse {
	var variants []ProductVariantResponse
	for _, variant := range p.Variants {
		variants = append(variants, ToProductVariantResponse(variant))
	}
	return ProductResponse{
		ID:             p.ID,
		OrganizationID: p.OrganizationID,
		Name:           p.Name,
		Description:    p.Description,
		Status:         p.Status,
		CreatedBy:      p.CreatedBy,
		Variants:       variants,
	}
}
