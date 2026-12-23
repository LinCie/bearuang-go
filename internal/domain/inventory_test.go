package domain_test

import (
	"bearuang/internal/domain"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestStockMovementDelta(t *testing.T) {
	for kind, want := range map[domain.StockMovementType]int{"purchase": 5, "sale": -5, "adjustment_increase": 5, "adjustment_decrease": -5} {
		t.Run(string(kind), func(t *testing.T) {
			m := domain.StockMovement{Type: kind, Quantity: 5}
			require.Equal(t, want, m.Delta())
		})
	}
}
