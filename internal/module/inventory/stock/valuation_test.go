package stock

import (
	"math"
	"testing"

	"bearuang/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestCalculateValuation(t *testing.T) {
	for _, tc := range []struct {
		name                string
		stock               int
		value               string
		kind                domain.StockMovementType
		qty                 int
		cost                *int64
		unit, change, after string
	}{
		{"first receipt", 0, "0.000000", "purchase", 2, new(int64(10)), "10.000000", "20.000000", "20.000000"},
		{"weighted receipt", 2, "20.000000", "purchase", 1, new(int64(11)), "11.000000", "11.000000", "31.000000"},
		{"free receipt", 2, "20.000000", "purchase", 1, new(int64(0)), "0.000000", "0.000000", "20.000000"},
		{"opening count", 0, "0.000000", "adjustment_increase", 3, new(int64(4)), "4.000000", "12.000000", "12.000000"},
		{"found", 3, "31.000000", "adjustment_increase", 2, nil, "10.333333", "20.666667", "51.666667"},
		{"sale rounds total not unit", 3, "31.000000", "sale", 2, nil, "10.333333", "-20.666667", "10.333333"},
		{"loss rounds half up", 2, "1.000001", "adjustment_decrease", 1, nil, "0.500001", "-0.500001", "0.500000"},
		{"deplete", 3, "31.000000", "sale", 3, nil, "10.333333", "-31.000000", "0.000000"},
		{"free depletion", 1, "0.000000", "adjustment_decrease", 1, nil, "0.000000", "0.000000", "0.000000"},
		{"maximum receipt", 0, "0.000000", "purchase", math.MaxInt32, new(int64(math.MaxInt64)), "9223372036854775807.000000", "19807040619342712359383728129.000000", "19807040619342712359383728129.000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := domain.StockMovement{Type: tc.kind, Quantity: tc.qty, AcquisitionCost: tc.cost}
			got, err := calculateValuation(domain.StockValuation{Quantity: tc.stock, InventoryValue: tc.value}, m)
			require.NoError(t, err)
			require.Equal(t, domain.MovementValuation{UnitCost: tc.unit, ValueChange: tc.change, QuantityAfter: tc.stock + m.Delta(), InventoryValueAfter: tc.after}, got)
		})
	}
}

func TestValuationRejected(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stock int
		kind  domain.StockMovementType
		cost  *int64
		want  error
	}{
		{"opening cost missing", 0, "adjustment_increase", nil, domain.ErrStockInvalidInput},
		{"found cost supplied", 1, "adjustment_increase", new(int64(0)), domain.ErrStockInvalidInput},
		{"no stock", 0, "sale", nil, domain.ErrInsufficientStock},
		{"excess loss", 1, "adjustment_decrease", nil, domain.ErrInsufficientStock},
		{"capacity", math.MaxInt32, "purchase", new(int64(1)), domain.ErrStockCapacityExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := calculateValuation(domain.StockValuation{Quantity: tc.stock, InventoryValue: "0.000000"}, domain.StockMovement{Type: tc.kind, Quantity: 2, AcquisitionCost: tc.cost})
			require.ErrorIs(t, err, tc.want)
			require.Zero(t, got)
		})
	}
}
