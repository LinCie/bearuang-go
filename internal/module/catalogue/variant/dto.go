package variant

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

type UpdateProductVariantRequest struct {
	Name        string                 `json:"name" validate:"required"`
	Description *string                `json:"description"`
	Price       int64                  `json:"price" validate:"gte=0"`
	Currency    string                 `json:"currency" validate:"omitempty"`
	Stock       int                    `json:"stock" validate:"gte=0"`
	SKU         string                 `json:"sku" validate:"required"`
	Status      domain.CatalogueStatus `json:"status" validate:"required,oneof=active inactive"`
}

func (r UpdateProductVariantRequest) ToDomain() domain.ProductVariant {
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

func ToResponse(v domain.ProductVariant) ProductVariantResponse {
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
