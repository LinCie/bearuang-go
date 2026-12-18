package domain

import (
	"errors"
	"time"
)

type CatalogueStatus string

const (
	CatalogueStatusActive   CatalogueStatus = "active"
	CatalogueStatusInactive CatalogueStatus = "inactive"
)

const DefaultCurrency = "IDR"

type Category struct {
	ID             string  `db:"id"`
	OrganizationID string  `db:"organization_id"`
	Name           string  `db:"name"`
	ParentID       *string `db:"parent_id"`
}

type Product struct {
	CategoryID     *string          `db:"category_id"`
	ID             string           `db:"id"`
	OrganizationID string           `db:"organization_id"`
	Name           string           `db:"name"`
	Description    string           `db:"description"`
	Status         CatalogueStatus  `db:"status"`
	CreatedBy      string           `db:"created_by"`
	CreatedAt      time.Time        `db:"created_at"`
	UpdatedAt      time.Time        `db:"updated_at"`
	DeletedAt      *time.Time       `db:"deleted_at"`
	Variants       []ProductVariant `db:"-"`
}

type ProductVariant struct {
	ID             string          `db:"id"`
	OrganizationID string          `db:"organization_id"`
	ProductID      string          `db:"product_id"`
	Name           string          `db:"name"`
	Description    *string         `db:"description"`
	Price          int64           `db:"price"`
	Currency       string          `db:"currency"`
	Stock          int             `db:"stock"`
	SKU            string          `db:"sku"`
	Status         CatalogueStatus `db:"status"`
	CreatedBy      string          `db:"created_by"`
	CreatedAt      time.Time       `db:"created_at"`
	UpdatedAt      time.Time       `db:"updated_at"`
	DeletedAt      *time.Time      `db:"deleted_at"`
}

var (
	ErrCategoryNotFound             = errors.New("category not found")
	ErrCategoryInvalidInput         = errors.New("category name is required")
	ErrCategoryInvalidID            = errors.New("category id must be a valid UUID")
	ErrCategoryConflict             = errors.New("category conflicts with existing hierarchy")
	ErrCategoryNotEmpty             = errors.New("category has children or products")
	ErrCategoryStorageFailed        = errors.New("category storage operation failed")
	ErrProductNotFound              = errors.New("product not found")
	ErrProductNotSoftDeleted        = errors.New("product must be soft deleted before permanent deletion")
	ErrProductStorageFailed         = errors.New("product storage operation failed")
	ErrProductVariantNotFound       = errors.New("product variant not found")
	ErrProductVariantNotSoftDeleted = errors.New("product variant must be soft deleted before permanent deletion")
	ErrProductVariantSKUConflict    = errors.New("product variant sku already exists")
	ErrProductVariantStorageFailed  = errors.New("product variant storage operation failed")
)
