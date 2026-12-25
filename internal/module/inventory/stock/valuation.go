package stock

import (
	"math"
	"math/big"

	"bearuang/internal/domain"
)

func validateCost(m domain.StockMovement) error {
	if m.AcquisitionCost == nil {
		if m.Type == domain.StockMovementTypePurchase {
			return domain.ErrStockInvalidInput
		}
		return nil
	}
	if *m.AcquisitionCost < 0 || (m.Type != domain.StockMovementTypePurchase && m.Type != domain.StockMovementTypeAdjustmentIncrease) {
		return domain.ErrStockInvalidInput
	}
	return nil
}

func calculateValuation(before domain.StockValuation, movement domain.StockMovement) (domain.MovementValuation, error) {
	var result domain.MovementValuation
	quantity := before.Quantity + movement.Delta()
	if quantity < 0 {
		return result, domain.ErrInsufficientStock
	}
	if quantity > math.MaxInt32 {
		return result, domain.ErrStockCapacityExceeded
	}
	if movement.Type == domain.StockMovementTypeAdjustmentIncrease && (before.Quantity == 0) != (movement.AcquisitionCost != nil) {
		return result, domain.ErrStockInvalidInput
	}
	value, ok := new(big.Rat).SetString(before.InventoryValue)
	if !ok {
		return result, domain.ErrStockValuationMissing
	}
	unit := new(big.Rat)
	if movement.AcquisitionCost != nil {
		unit.SetInt64(*movement.AcquisitionCost)
	} else {
		unit.Quo(value, big.NewRat(int64(before.Quantity), 1))
	}

	// Round the extended amount, not the WAC. Apply that same posted amount
	// to the balance so the ledger reconciles even at half-unit ties.
	change := new(big.Rat).Mul(unit, big.NewRat(int64(movement.Delta()), 1))
	result.UnitCost = unit.FloatString(6)
	result.ValueChange = change.FloatString(6)
	change.SetString(result.ValueChange)
	result.QuantityAfter = quantity
	result.InventoryValueAfter = value.Add(value, change).FloatString(6)
	return result, nil
}
