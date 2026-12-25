package stock_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/inventory/stock"
	"bearuang/internal/module/inventory/stock/mock"
	"bearuang/internal/pagination"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func movement() domain.StockMovement {
	return domain.StockMovement{OrganizationID: "org", WarehouseID: "019d0000-0000-7000-8000-000000000001", VariantID: "019d0000-0000-7000-8000-000000000002", CreatedBy: "user", Type: "purchase", Quantity: 7}
}

func TestStockBalanceService(t *testing.T) {
	failure := errors.New("storage")
	for _, tc := range []struct {
		name                     string
		params                   pagination.Params
		total                    int64
		warehouseErr, variantErr error
	}{
		{"default", pagination.Params{Limit: 20}, 1, nil, nil},
		{"page", pagination.Params{Limit: 1, Offset: 2}, 3, nil, nil},
		{"empty", pagination.Params{Limit: 20}, 0, nil, nil},
		{"past end", pagination.Params{Limit: 1, Offset: 3}, 2, nil, nil},
		{"missing", pagination.Params{Limit: 20}, 0, domain.ErrWarehouseNotFound, domain.ErrProductVariantNotFound},
		{"failure", pagination.Params{Limit: 20}, 0, failure, failure},
	} {
		t.Run("warehouse/"+tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockStockRepository(ctrl)
			svc := stock.NewService(repo, mock.NewMockTransactionManager(ctrl), mock.NewMockAuditLogger(ctrl))
			want := pagination.Result[stock.WarehouseStockItem]{Total: tc.total}
			if tc.warehouseErr == nil {
				want.Data = []stock.WarehouseStockItem{}
				if tc.total > int64(tc.params.Offset) {
					want.Data = append(want.Data, stock.WarehouseStockItem{VariantID: "variant", Quantity: 5})
				}
			}
			repo.EXPECT().ListWarehouseStocks(t.Context(), "org", "warehouse", tc.params).Return(want, tc.warehouseErr)
			got, err := svc.ListWarehouseStocks(t.Context(), "org", "warehouse", tc.params)
			require.ErrorIs(t, err, tc.warehouseErr)
			require.Equal(t, want, got)
		})
		t.Run("variant/"+tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockStockRepository(ctrl)
			svc := stock.NewService(repo, mock.NewMockTransactionManager(ctrl), mock.NewMockAuditLogger(ctrl))
			want := pagination.Result[stock.VariantStockItem]{Total: tc.total}
			if tc.variantErr == nil {
				want.Data = []stock.VariantStockItem{}
				if tc.total > int64(tc.params.Offset) {
					want.Data = append(want.Data, stock.VariantStockItem{WarehouseID: "warehouse", Quantity: 5})
				}
			}
			repo.EXPECT().ListVariantStocks(t.Context(), "org", "product", "variant", tc.params).Return(want, tc.variantErr)
			got, err := svc.ListVariantStocks(t.Context(), "org", "product", "variant", tc.params)
			require.ErrorIs(t, err, tc.variantErr)
			require.Equal(t, want, got)
		})
	}
}

func TestMovementHistoryService(t *testing.T) {
	m := movement()
	m.ID = "019d0000-0000-7000-8000-000000000003"
	failure := errors.New("storage")
	for _, tc := range []struct {
		name   string
		filter stock.MovementFilter
		params pagination.Params
		empty  bool
		err    error
	}{
		{"default", stock.MovementFilter{}, pagination.Params{Limit: 20}, false, nil},
		{"warehouse", stock.MovementFilter{WarehouseID: m.WarehouseID}, pagination.Params{Limit: 20}, false, nil},
		{"variant", stock.MovementFilter{VariantID: m.VariantID}, pagination.Params{Limit: 20}, false, nil},
		{"combined", stock.MovementFilter{WarehouseID: m.WarehouseID, VariantID: m.VariantID, Type: m.Type}, pagination.Params{Limit: 1, Offset: 2}, false, nil},
		{"empty", stock.MovementFilter{}, pagination.Params{Limit: 20}, true, nil},
		{"failure", stock.MovementFilter{}, pagination.Params{Limit: 20}, false, failure},
	} {
		t.Run("list/"+tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockStockRepository(ctrl)
			svc := stock.NewService(repo, mock.NewMockTransactionManager(ctrl), mock.NewMockAuditLogger(ctrl))
			var want pagination.Result[domain.StockMovement]
			if tc.empty {
				want.Data = []domain.StockMovement{}
			} else if tc.err == nil {
				want.Data = []domain.StockMovement{m}
				want.Total = int64(tc.params.Offset + 1)
			}
			repo.EXPECT().ListMovements(gomock.Any(), m.OrganizationID, tc.filter, tc.params).Return(want, tc.err)
			got, err := svc.ListMovements(t.Context(), m.OrganizationID, tc.filter, tc.params)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, want, got)
		})
	}
	for _, tc := range []struct {
		name, id string
		err      error
	}{{"success", m.ID, nil}, {"missing", m.ID, domain.ErrStockMovementNotFound}, {"invalid", "bad", domain.ErrStockInvalidInput}, {"failure", m.ID, failure}} {
		t.Run("find/"+tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockStockRepository(ctrl)
			svc := stock.NewService(repo, mock.NewMockTransactionManager(ctrl), mock.NewMockAuditLogger(ctrl))
			var want domain.StockMovement
			if tc.err == nil {
				want = m
			}
			repo.EXPECT().FindMovement(gomock.Any(), m.OrganizationID, tc.id).Return(want, tc.err)
			got, err := svc.FindMovement(t.Context(), m.OrganizationID, tc.id)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, want, got)
		})
	}
}

func TestCreateMovementInvalid(t *testing.T) {
	blank := " \t\n"
	for name, change := range map[string]func(*domain.StockMovement){
		"missing cost":         func(m *domain.StockMovement) { m.AcquisitionCost = nil },
		"negative cost":        func(m *domain.StockMovement) { m.AcquisitionCost = new(int64(-1)) },
		"sale cost":            func(m *domain.StockMovement) { m.Type = "sale" },
		"loss cost":            func(m *domain.StockMovement) { m.Type = "adjustment_decrease"; m.Reason = new("count") },
		"missing organization": func(m *domain.StockMovement) { m.OrganizationID = "" },
		"missing actor":        func(m *domain.StockMovement) { m.CreatedBy = "" },
		"missing warehouse":    func(m *domain.StockMovement) { m.WarehouseID = "" },
		"missing variant":      func(m *domain.StockMovement) { m.VariantID = "" },
		"unknown type":         func(m *domain.StockMovement) { m.Type = "transfer" },
		"zero":                 func(m *domain.StockMovement) { m.Quantity = 0 },
		"negative":             func(m *domain.StockMovement) { m.Quantity = -1 },
		"overflow":             func(m *domain.StockMovement) { m.Quantity = math.MaxInt32 + 1 },
		"missing reason":       func(m *domain.StockMovement) { m.Type = "adjustment_increase" },
		"blank reason":         func(m *domain.StockMovement) { m.Type = "adjustment_decrease"; m.Reason = &blank },
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			svc := stock.NewService(mock.NewMockStockRepository(ctrl), mock.NewMockTransactionManager(ctrl), mock.NewMockAuditLogger(ctrl))
			m := movement()
			m.AcquisitionCost = new(int64(10))
			change(&m)
			got, err := svc.CreateMovement(t.Context(), m)
			require.ErrorIs(t, err, domain.ErrStockInvalidInput)
			require.Zero(t, got)
		})
	}
}

func TestCreateMovement(t *testing.T) {
	failure := errors.New("dependency failed")
	for _, tc := range []struct {
		name  string
		kind  domain.StockMovementType
		delta int
		fail  string
		err   error
	}{
		{"purchase", "purchase", 7, "", nil}, {"sale", "sale", -7, "", nil},
		{"found", "adjustment_increase", 7, "", nil}, {"damaged", "adjustment_decrease", -7, "", nil},
		{"begin", "purchase", 7, "begin", failure}, {"commit", "sale", -7, "commit", failure},
		{"warehouse missing", "purchase", 7, "warehouse", domain.ErrWarehouseNotFound},
		{"warehouse error", "purchase", 7, "warehouse", failure},
		{"variant missing", "sale", -7, "variant", domain.ErrProductVariantNotFound},
		{"variant error", "sale", -7, "variant", failure},
		{"increase error", "purchase", 7, "balance", failure}, {"decrease error", "sale", -7, "balance", failure},
		{"oversell", "sale", -7, "balance", domain.ErrInsufficientStock},
		{"excess loss", "adjustment_decrease", -7, "balance", domain.ErrInsufficientStock},
		{"warehouse full", "purchase", 7, "balance", domain.ErrStockCapacityExceeded},
		{"variant full", "purchase", 7, "aggregate", domain.ErrStockCapacityExceeded},
		{"aggregate error", "sale", -7, "aggregate", failure},
		{"missing opening cost", "adjustment_increase", 7, "opening", domain.ErrStockInvalidInput},
		{"override WAC", "adjustment_increase", 7, "override", domain.ErrStockInvalidInput},
		{"read valuation", "purchase", 7, "read", failure},
		{"missing valuation", "sale", -7, "read", domain.ErrStockValuationMissing},
		{"save valuation", "sale", -7, "save", failure},
		{"insert error", "purchase", 7, "insert", failure}, {"audit error", "purchase", 7, "audit", failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := mock.NewMockStockRepository(ctrl)
			tx := mock.NewMockTransactionManager(ctrl)
			audit := mock.NewMockAuditLogger(ctrl)
			svc := stock.NewService(repo, tx, audit)
			input := movement()
			input.Type = tc.kind
			if tc.kind == "purchase" || tc.fail == "override" {
				input.AcquisitionCost = new(int64(12))
			}
			normalized := input
			normalized.MovementValuation = domain.MovementValuation{UnitCost: "10.000000", ValueChange: "-70.000000", QuantityAfter: 3, InventoryValueAfter: "30.000000"}
			if tc.kind == "purchase" {
				normalized.MovementValuation = domain.MovementValuation{UnitCost: "12.000000", ValueChange: "84.000000", QuantityAfter: 17, InventoryValueAfter: "184.000000"}
			}
			if tc.kind == "adjustment_increase" {
				normalized.MovementValuation = domain.MovementValuation{UnitCost: "10.000000", ValueChange: "70.000000", QuantityAfter: 17, InventoryValueAfter: "170.000000"}
			}
			if tc.kind == "adjustment_increase" || tc.kind == "adjustment_decrease" {
				raw, clean := "  count  ", "count"
				input.Reason = &raw
				normalized.Reason = &clean
			}
			created := normalized
			created.ID = "movement"
			ctx := t.Context()
			txCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			tx.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, fn func(context.Context) error) error {
				if tc.fail == "begin" {
					return tc.err
				}
				if err := fn(txCtx); err != nil {
					return err
				}
				if tc.fail == "commit" {
					return tc.err
				}
				return nil
			})
			setup := func() {
				if tc.fail == "begin" {
					return
				}
				at := func(stage string) error {
					if tc.fail == stage {
						return tc.err
					}
					return nil
				}
				org, w, v := input.OrganizationID, input.WarehouseID, input.VariantID
				repo.EXPECT().LockWarehouse(txCtx, org, w).Return(at("warehouse"))
				if tc.fail == "warehouse" {
					return
				}
				repo.EXPECT().LockVariant(txCtx, org, v).Return(at("variant"))
				if tc.fail == "variant" {
					return
				}
				before := domain.StockValuation{Quantity: 10, InventoryValue: "100.000000"}
				if tc.fail == "opening" {
					before = domain.StockValuation{InventoryValue: "0.000000"}
				}
				repo.EXPECT().GetValuation(txCtx, org, v).Return(before, at("read"))
				if tc.fail == "read" || tc.fail == "opening" || tc.fail == "override" {
					return
				}
				if tc.delta > 0 {
					repo.EXPECT().IncreaseWarehouseStock(txCtx, org, w, v, 7).Return(at("balance"))
				} else {
					repo.EXPECT().DecreaseWarehouseStock(txCtx, org, w, v, 7).Return(at("balance"))
				}
				if tc.fail == "balance" {
					return
				}
				repo.EXPECT().ApplyVariantStockChange(txCtx, org, v, tc.delta).Return(at("aggregate"))
				if tc.fail == "aggregate" {
					return
				}
				repo.EXPECT().SaveValuation(txCtx, org, v, normalized.InventoryValueAfter).Return(at("save"))
				if tc.fail == "save" {
					return
				}
				repo.EXPECT().CreateMovement(txCtx, normalized).Return(created, at("insert"))
				if tc.fail == "insert" {
					return
				}
				audit.EXPECT().Record(txCtx, input.CreatedBy, domain.AuditModuleInventoryStockMovement, domain.AuditActionCreate, created.ID).Return(domain.AuditLog{}, at("audit"))
			}
			setup()
			got, err := svc.CreateMovement(ctx, input)
			require.ErrorIs(t, err, tc.err)
			if tc.err != nil {
				require.Zero(t, got)
			} else {
				require.Equal(t, created, got)
			}
		})
	}
}
