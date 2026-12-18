package product

import (
	"bearuang/internal/domain"
	"bearuang/internal/pagination"
)

type ListParams struct {
	pagination.Params
	CategoryID string `json:"category_id,omitempty"`
}

type CreateVariantInput struct {
	Name        string                 `json:"name" validate:"required"`
	Description *string                `json:"description"`
	Price       int64                  `json:"price" validate:"gte=0"`
	Currency    string                 `json:"currency" validate:"omitempty"`
	Stock       int                    `json:"stock" validate:"gte=0"`
	SKU         string                 `json:"sku" validate:"required"`
	Status      domain.CatalogueStatus `json:"status" validate:"omitempty,oneof=active inactive"`
}

type CreateRequest struct {
	Name        string                 `json:"name" validate:"required"`
	Description string                 `json:"description" validate:"required"`
	Status      domain.CatalogueStatus `json:"status" validate:"omitempty,oneof=active inactive"`
	Variants    []CreateVariantInput   `json:"variants" validate:"omitempty,dive"`
}

type UpdateRequest struct {
	Name        string                 `json:"name" validate:"required"`
	Description string                 `json:"description" validate:"required"`
	Status      domain.CatalogueStatus `json:"status" validate:"required,oneof=active inactive"`
}

type VariantResponse struct {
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

type ProductResponse struct {
	ID             string                 `json:"id"`
	OrganizationID string                 `json:"organization_id"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description"`
	Status         domain.CatalogueStatus `json:"status"`
	CreatedBy      string                 `json:"created_by"`
	Variants       []VariantResponse      `json:"variants,omitempty"`
}
