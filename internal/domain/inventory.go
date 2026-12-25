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

type StockValuation struct {
	Quantity       int    `db:"stock"`
	InventoryValue string `db:"inventory_value"`
}

// MovementValuation records exact decimal amounts at six fractional digits.
type MovementValuation struct {
	UnitCost            string `db:"unit_cost"`
	ValueChange         string `db:"value_change"`
	QuantityAfter       int    `db:"quantity_after"`
	InventoryValueAfter string `db:"inventory_value_after"`
}

type StockMovement struct {
	AcquisitionCost *int64 `db:"-"`
	MovementValuation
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
	ErrStockValuationMissing   = errors.New("missing valuation for positive stock")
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
