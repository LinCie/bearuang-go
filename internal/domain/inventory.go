package domain

import (
	"errors"
	"time"
)

type StockMovementType string

const (
	StockMovementTypePurchase           StockMovementType = "purchase"
	StockMovementTypeSale               StockMovementType = "sale"
	StockMovementTypeAdjustmentIncrease StockMovementType = "adjustment_increase"
	StockMovementTypeAdjustmentDecrease StockMovementType = "adjustment_decrease"
)

type StockMovement struct {
	ID             string            `db:"id"`
	OrganizationID string            `db:"organization_id"`
	WarehouseID    string            `db:"warehouse_id"`
	VariantID      string            `db:"variant_id"`
	Type           StockMovementType `db:"type"`
	Quantity       int               `db:"quantity"`
	Reason         *string           `db:"reason"`
	CreatedBy      string            `db:"created_by"`
	CreatedAt      time.Time         `db:"created_at"`
}

func (m StockMovement) Delta() int {
	switch m.Type {
	case StockMovementTypePurchase, StockMovementTypeAdjustmentIncrease:
		return m.Quantity
	case StockMovementTypeSale, StockMovementTypeAdjustmentDecrease:
		return -m.Quantity
	default:
		return 0
	}
}

type Warehouse struct {
	ID             string     `db:"id"`
	OrganizationID string     `db:"organization_id"`
	Name           string     `db:"name"`
	CreatedAt      time.Time  `db:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at"`
	DeletedAt      *time.Time `db:"deleted_at"`
}

var (
	ErrStockMovementNotFound   = errors.New("stock movement not found")
	ErrStockInvalidInput       = errors.New("invalid stock movement")
	ErrInsufficientStock       = errors.New("insufficient warehouse stock")
	ErrStockCapacityExceeded   = errors.New("stock capacity exceeded")
	ErrStockConflict           = errors.New("inventory prevents deletion")
	ErrWarehouseNotFound       = errors.New("warehouse not found")
	ErrWarehouseInvalidInput   = errors.New("warehouse name is required")
	ErrWarehouseInvalidID      = errors.New("warehouse id must be a valid UUID")
	ErrWarehouseNotSoftDeleted = errors.New("warehouse must be soft deleted before permanent deletion")
	ErrWarehouseStorageFailed  = errors.New("warehouse storage operation failed")
)
