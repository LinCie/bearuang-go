package stock

import (
	"time"

	"bearuang/internal/domain"
)

type WarehouseStockItem struct {
	ProductID   string `db:"product_id" json:"product_id"`
	ProductName string `db:"product_name" json:"product_name"`
	VariantID   string `db:"variant_id" json:"variant_id"`
	VariantName string `db:"variant_name" json:"variant_name"`
	SKU         string `db:"sku" json:"sku"`
	Quantity    int    `db:"quantity" json:"quantity"`
}

type VariantStockItem struct {
	WarehouseID   string `db:"warehouse_id" json:"warehouse_id"`
	WarehouseName string `db:"warehouse_name" json:"warehouse_name"`
	Quantity      int    `db:"quantity" json:"quantity"`
}

type MovementFilter struct {
	WarehouseID string                   `validate:"omitempty,uuid_rfc4122"`
	VariantID   string                   `validate:"omitempty,uuid_rfc4122"`
	Type        domain.StockMovementType `validate:"omitempty,oneof=purchase sale adjustment_increase adjustment_decrease"`
}

type CreateStockMovementRequest struct {
	UnitCost    *int64                   `json:"unit_cost"`
	WarehouseID string                   `json:"warehouse_id" validate:"required,uuid_rfc4122"`
	VariantID   string                   `json:"variant_id" validate:"required,uuid_rfc4122"`
	Type        domain.StockMovementType `json:"type" validate:"required,oneof=purchase sale adjustment_increase adjustment_decrease"`
	Quantity    int                      `json:"quantity" validate:"required,gte=1,lte=2147483647"`
	Reason      *string                  `json:"reason"`
}

func (r CreateStockMovementRequest) ToDomain() domain.StockMovement {
	return domain.StockMovement{
		WarehouseID:     r.WarehouseID,
		VariantID:       r.VariantID,
		Type:            r.Type,
		Quantity:        r.Quantity,
		AcquisitionCost: r.UnitCost,
		Reason:          r.Reason,
	}
}

type StockMovementResponse struct {
	ID          string                   `json:"id"`
	WarehouseID string                   `json:"warehouse_id"`
	VariantID   string                   `json:"variant_id"`
	Type        domain.StockMovementType `json:"type"`
	Quantity    int                      `json:"quantity"`
	Reason      *string                  `json:"reason"`
	CreatedBy   string                   `json:"created_by"`
	CreatedAt   time.Time                `json:"created_at"`
}

func ToResponse(m domain.StockMovement) StockMovementResponse {
	return StockMovementResponse{
		ID:          m.ID,
		WarehouseID: m.WarehouseID,
		VariantID:   m.VariantID,
		Type:        m.Type,
		Quantity:    m.Quantity,
		Reason:      m.Reason,
		CreatedBy:   m.CreatedBy,
		CreatedAt:   m.CreatedAt,
	}
}
