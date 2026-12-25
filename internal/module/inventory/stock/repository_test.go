//go:build integration

package stock_test

import (
	"context"
	"errors"
	"math"
	"strconv"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/product"
	"bearuang/internal/module/catalogue/variant"
	"bearuang/internal/module/inventory/stock"
	"bearuang/internal/module/inventory/warehouse"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/database"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStockBalanceRepository(t *testing.T) {
	db := testutil.NewTestDB(t)
	ctx := t.Context()
	f := fixture.NewDatabase(db)
	org, other, actor := f.NewOrganization(t), f.NewOrganization(t), f.NewPrincipal(t)
	p := f.NewProduct(t, org, actor)
	q := f.NewProduct(t, org, actor)
	v, twin, small := f.NewProductVariant(t, p), f.NewProductVariant(t, p), f.NewProductVariant(t, p)
	first := f.NewProductVariant(t, q)
	fresh := f.NewProductVariant(t, p)
	fv := f.NewProductVariant(t, f.NewProduct(t, other, actor))
	_, err := db.Exec(`UPDATE products SET name='Apple' WHERE id=$1`, q.ID)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE product_variants SET name='Small' WHERE id=$1`, small.ID)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE product_variants SET status='inactive' WHERE id=$1`, v.ID)
	require.NoError(t, err)
	repo := stock.NewRepository(db)
	defaults := pagination.Params{Limit: 20}
	type W = stock.WarehouseStockItem
	type V = stock.VariantStockItem
	t.Run("no warehouses", func(t *testing.T) {
		got, err := repo.ListVariantStocks(ctx, org.ID, p.ID, v.ID, defaults)
		require.NoError(t, err)
		require.Equal(t, pagination.Result[V]{Data: []V{}}, got)
	})
	create := func(orgID, name string) string {
		w, err := warehouse.NewRepository(db).Create(ctx, domain.Warehouse{OrganizationID: orgID, Name: name})
		require.NoError(t, err)
		return w.ID
	}
	b, a, c, d := create(org.ID, "B"), create(org.ID, "A"), create(org.ID, "B"), create(org.ID, "D")
	foreign := create(other.ID, "Foreign")
	if b > c {
		b, c = c, b
	}
	for _, row := range []struct {
		org, w, id string
		qty        int
	}{
		{org.ID, a, v.ID, 7}, {org.ID, a, twin.ID, 3}, {org.ID, a, small.ID, 4}, {org.ID, a, first.ID, 5},
		{org.ID, b, v.ID, 9}, {org.ID, c, v.ID, 1}, {org.ID, d, twin.ID, 2}, {other.ID, foreign, fv.ID, 6},
	} {
		require.NoError(t, repo.IncreaseWarehouseStock(ctx, row.org, row.w, row.id, row.qty))
	}
	require.NoError(t, repo.DecreaseWarehouseStock(ctx, org.ID, c, v.ID, 1))
	items := []W{
		{ProductID: q.ID, ProductName: "Apple", VariantID: first.ID, VariantName: first.Name, SKU: first.SKU, Quantity: 5},
		{ProductID: p.ID, ProductName: p.Name, VariantID: v.ID, VariantName: v.Name, SKU: v.SKU, Quantity: 7},
		{ProductID: p.ID, ProductName: p.Name, VariantID: twin.ID, VariantName: twin.Name, SKU: twin.SKU, Quantity: 3},
		{ProductID: p.ID, ProductName: p.Name, VariantID: small.ID, VariantName: "Small", SKU: small.SKU, Quantity: 4},
	}
	if v.ID > twin.ID {
		items[1], items[2] = items[2], items[1]
	}
	locations := []V{{WarehouseID: a, WarehouseName: "A", Quantity: 7}, {WarehouseID: b, WarehouseName: "B", Quantity: 9}, {WarehouseID: c, WarehouseName: "B"}, {WarehouseID: d, WarehouseName: "D"}}
	for _, tc := range []struct {
		name       string
		params     pagination.Params
		start, end int
	}{
		{"all", defaults, 0, 4}, {"page", pagination.Params{Limit: 2, Offset: 1}, 1, 3}, {"past end", pagination.Params{Limit: 1, Offset: 5}, 4, 4},
	} {
		t.Run("warehouse/"+tc.name, func(t *testing.T) {
			page, err := repo.ListWarehouseStocks(ctx, org.ID, a, tc.params)
			require.NoError(t, err)
			require.Equal(t, pagination.Result[W]{Data: items[tc.start:tc.end], Total: 4}, page)
		})
		t.Run("variant/"+tc.name, func(t *testing.T) {
			page, err := repo.ListVariantStocks(ctx, org.ID, p.ID, v.ID, tc.params)
			require.NoError(t, err)
			require.Equal(t, pagination.Result[V]{Data: locations[tc.start:tc.end], Total: 4}, page)
		})
	}
	t.Run("depleted warehouse", func(t *testing.T) {
		page, err := repo.ListWarehouseStocks(ctx, org.ID, c, defaults)
		require.NoError(t, err)
		require.Equal(t, pagination.Result[W]{Data: []W{}}, page)
	})
	t.Run("never stocked", func(t *testing.T) {
		page, err := repo.ListVariantStocks(ctx, org.ID, p.ID, fresh.ID, defaults)
		require.NoError(t, err)
		require.Zero(t, testutil.CountRows(t, db, `SELECT count(*) FROM warehouse_stocks WHERE variant_id=$1`, fresh.ID))
		want := append([]V(nil), locations...)
		for i := range want {
			want[i].Quantity = 0
		}
		require.Equal(t, pagination.Result[V]{Data: want, Total: 4}, page)
	})
	for name, id := range map[string]string{"missing": p.ID, "foreign": foreign} {
		t.Run("warehouse/"+name, func(t *testing.T) {
			got, err := repo.ListWarehouseStocks(ctx, org.ID, id, defaults)
			require.ErrorIs(t, err, domain.ErrWarehouseNotFound)
			require.Zero(t, got)
		})
	}
	for _, tc := range []struct{ name, product, variant string }{
		{"missing product", a, v.ID}, {"missing variant", p.ID, a}, {"wrong product", q.ID, v.ID}, {"foreign", fv.ProductID, fv.ID}, {"foreign variant", p.ID, fv.ID}, {"foreign product", fv.ProductID, v.ID},
	} {
		t.Run("variant/"+tc.name, func(t *testing.T) {
			got, err := repo.ListVariantStocks(ctx, org.ID, tc.product, tc.variant, defaults)
			require.ErrorIs(t, err, domain.ErrProductVariantNotFound)
			require.Zero(t, got)
		})
	}
	for table, id := range map[string]string{"warehouses": a, "product_variants": v.ID, "products": p.ID} {
		t.Run("deleted/"+table, func(t *testing.T) {
			set := func(value any) {
				_, err := db.Exec(`UPDATE `+table+` SET deleted_at=$1 WHERE id=$2`, value, id)
				require.NoError(t, err)
			}
			set(time.Now())
			defer set(nil)
			wp, we := repo.ListWarehouseStocks(ctx, org.ID, a, defaults)
			vp, ve := repo.ListVariantStocks(ctx, org.ID, p.ID, v.ID, defaults)
			if table == "warehouses" {
				assert.ErrorIs(t, we, domain.ErrWarehouseNotFound)
				assert.Zero(t, wp)
				assert.NoError(t, ve)
				assert.Equal(t, pagination.Result[V]{Data: locations[1:], Total: 3}, vp)
				return
			}
			assert.ErrorIs(t, ve, domain.ErrProductVariantNotFound)
			assert.Zero(t, vp)
			assert.NoError(t, we)
			var want []W
			for _, item := range items {
				if item.VariantID != v.ID && (table != "products" || item.ProductID != p.ID) {
					want = append(want, item)
				}
			}
			assert.Equal(t, pagination.Result[W]{Data: want, Total: int64(len(want))}, wp)
		})
	}
	t.Run("storage errors", func(t *testing.T) {
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		wp, err := repo.ListWarehouseStocks(canceled, org.ID, a, defaults)
		assert.ErrorIs(t, err, context.Canceled)
		assert.Zero(t, wp)
		vp, err := repo.ListVariantStocks(canceled, org.ID, p.ID, v.ID, defaults)
		assert.ErrorIs(t, err, context.Canceled)
		assert.Zero(t, vp)
	})
}

func TestMovementHistoryRepository(t *testing.T) {
	db := testutil.NewTestDB(t)
	ctx := t.Context()
	f := fixture.NewDatabase(db)
	org, other, actor := f.NewOrganization(t), f.NewOrganization(t), f.NewPrincipal(t)
	p := f.NewProduct(t, org, actor)
	v := f.NewProductVariant(t, p)
	v2 := f.NewProductVariant(t, f.NewProduct(t, org, actor))
	fv := f.NewProductVariant(t, f.NewProduct(t, other, actor))
	warehouseID := func(orgID, name string) string {
		t.Helper()
		w, err := warehouse.NewRepository(db).Create(ctx, domain.Warehouse{OrganizationID: orgID, Name: name})
		require.NoError(t, err)
		return w.ID
	}
	a, b, foreign := warehouseID(org.ID, "A"), warehouseID(org.ID, "B"), warehouseID(other.ID, "Foreign")
	repo := stock.NewRepository(db)
	add := func(orgID, w, id string, kind domain.StockMovementType, second int) domain.StockMovement {
		t.Helper()
		input := domain.StockMovement{OrganizationID: orgID, WarehouseID: w, VariantID: id, CreatedBy: actor.ID, Type: kind, Quantity: 2,
			MovementValuation: domain.MovementValuation{UnitCost: "10.000000", ValueChange: "20.000000", QuantityAfter: 2, InventoryValueAfter: "20.000000"}}
		if input.Delta() < 0 {
			input.ValueChange = "-20.000000"
		}
		if kind == "adjustment_increase" || kind == "adjustment_decrease" {
			reason := "count"
			input.Reason = &reason
		}
		m, err := repo.CreateMovement(ctx, input)
		require.NoError(t, err)
		require.NoError(t, db.Get(&m.CreatedAt, `UPDATE stock_movements SET created_at=$1 WHERE id=$2 RETURNING created_at`, time.Date(2026, 1, 1, 0, 0, second, 0, time.UTC), m.ID))
		return m
	}
	purchase := add(org.ID, a, v.ID, "purchase", 4)
	sale := add(org.ID, a, v.ID, "sale", 3)
	inc := add(org.ID, b, v.ID, "adjustment_increase", 2)
	dec := add(org.ID, a, v2.ID, "adjustment_decrease", 2)
	outside := add(other.ID, foreign, fv.ID, "purchase", 5)
	first, last := inc, dec
	if first.ID < last.ID {
		first, last = last, first
	}
	type filter = stock.MovementFilter
	type movements = []domain.StockMovement
	for _, tc := range []struct {
		name          string
		filter        filter
		limit, offset int
		total         int64
		want          movements
	}{
		{"newest with ties", filter{}, 20, 0, 4, movements{purchase, sale, first, last}},
		{"warehouse", filter{WarehouseID: a}, 20, 0, 3, movements{purchase, sale, dec}},
		{"variant", filter{VariantID: v.ID}, 20, 0, 3, movements{purchase, sale, inc}},
		{"filtered page", filter{WarehouseID: a}, 1, 1, 3, movements{sale}},
		{"past end", filter{}, 1, 4, 4, movements{}},
		{"purchase", filter{Type: "purchase"}, 20, 0, 1, movements{purchase}}, {"sale", filter{Type: "sale"}, 20, 0, 1, movements{sale}},
		{"increase", filter{Type: "adjustment_increase"}, 20, 0, 1, movements{inc}}, {"decrease", filter{Type: "adjustment_decrease"}, 20, 0, 1, movements{dec}},
		{"combined", filter{WarehouseID: a, VariantID: v.ID, Type: "sale"}, 20, 0, 1, movements{sale}},
		{"no intersection", filter{WarehouseID: b, VariantID: v.ID, Type: "sale"}, 20, 0, 0, movements{}},
		{"foreign warehouse", filter{WarehouseID: foreign}, 20, 0, 0, movements{}}, {"foreign variant", filter{VariantID: fv.ID}, 20, 0, 0, movements{}}, {"unknown", filter{VariantID: a}, 20, 0, 0, movements{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.ListMovements(ctx, org.ID, tc.filter, pagination.Params{Limit: tc.limit, Offset: tc.offset})
			require.NoError(t, err)
			assert.Equal(t, tc.total, got.Total)
			require.Equal(t, tc.want, got.Data)
		})
	}
	for _, m := range (movements{purchase, inc}) {
		t.Run("detail/"+string(m.Type), func(t *testing.T) {
			got, err := repo.FindMovement(ctx, org.ID, m.ID)
			require.NoError(t, err)
			require.Equal(t, m, got)
		})
	}
	for _, tc := range []struct {
		name, id string
		err      error
	}{{"missing", a, domain.ErrStockMovementNotFound}, {"foreign", outside.ID, domain.ErrStockMovementNotFound}, {"invalid", "bad", domain.ErrStockInvalidInput}} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.FindMovement(ctx, org.ID, tc.id)
			require.ErrorIs(t, err, tc.err)
			require.Zero(t, got)
		})
	}
	for table, id := range map[string]string{"warehouses": a, "product_variants": v.ID, "products": p.ID} {
		t.Run("deleted/"+table, func(t *testing.T) {
			setDeleted := func(value any) {
				t.Helper()
				_, err := db.Exec(`UPDATE `+table+` SET deleted_at=$1 WHERE id=$2`, value, id)
				require.NoError(t, err)
			}
			setDeleted(time.Now())
			defer setDeleted(nil)
			page, err := repo.ListMovements(ctx, org.ID, filter{WarehouseID: a, VariantID: v.ID}, pagination.Params{Limit: 20})
			require.NoError(t, err)
			assert.Equal(t, movements{purchase, sale}, page.Data)
			assert.EqualValues(t, 2, page.Total)
			got, err := repo.FindMovement(ctx, org.ID, purchase.ID)
			require.NoError(t, err)
			require.Equal(t, purchase, got)
		})
	}
	t.Run("storage errors", func(t *testing.T) {
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		_, err := repo.ListMovements(canceled, org.ID, filter{}, pagination.Params{Limit: 20})
		assert.ErrorIs(t, err, context.Canceled)
		_, err = repo.FindMovement(canceled, org.ID, purchase.ID)
		assert.ErrorIs(t, err, context.Canceled)
	})
}

func TestStockValuationRepository(t *testing.T) {
	db := testutil.NewTestDB(t)
	ctx := t.Context()
	f := fixture.NewDatabase(db)
	org, other, actor := f.NewOrganization(t), f.NewOrganization(t), f.NewPrincipal(t)
	p := f.NewProduct(t, org, actor)
	repo := stock.NewRepository(db)
	w, err := warehouse.NewRepository(db).Create(ctx, domain.Warehouse{OrganizationID: org.ID, Name: "Main"})
	require.NoError(t, err)
	t.Run("new variant", func(t *testing.T) {
		v := f.NewProductVariant(t, p)
		got, err := repo.GetValuation(ctx, org.ID, v.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StockValuation{InventoryValue: "0.000000"}, got)
	})
	t.Run("positive unvalued stock", func(t *testing.T) {
		v := f.NewProductVariant(t, p)
		require.NoError(t, repo.ApplyVariantStockChange(ctx, org.ID, v.ID, 1))
		_, err := repo.GetValuation(ctx, org.ID, v.ID)
		require.ErrorIs(t, err, domain.ErrStockValuationMissing)
	})
	t.Run("insert update and deplete", func(t *testing.T) {
		v := f.NewProductVariant(t, p)
		for _, step := range []struct {
			delta, qty int
			value      string
		}{{3, 3, "31.000000"}, {-1, 2, "20.666667"}, {-2, 0, "0.000000"}} {
			require.NoError(t, repo.ApplyVariantStockChange(ctx, org.ID, v.ID, step.delta))
			require.NoError(t, repo.SaveValuation(ctx, org.ID, v.ID, step.value))
			got, err := repo.GetValuation(ctx, org.ID, v.ID)
			require.NoError(t, err)
			require.Equal(t, domain.StockValuation{Quantity: step.qty, InventoryValue: step.value}, got)
			require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM stock_valuations WHERE variant_id=$1`, v.ID))
		}
	})
	t.Run("foreign variant", func(t *testing.T) {
		v := f.NewProductVariant(t, p)
		_, err := repo.GetValuation(ctx, other.ID, v.ID)
		require.ErrorIs(t, err, domain.ErrProductVariantNotFound)
		require.Error(t, repo.SaveValuation(ctx, other.ID, v.ID, "1.000000"))
	})
	t.Run("invalid values", func(t *testing.T) {
		v := f.NewProductVariant(t, p)
		for _, value := range []string{"-0.000001", "100000000000000000000000000000000"} {
			require.Error(t, repo.SaveValuation(ctx, org.ID, v.ID, value))
		}
		require.Zero(t, testutil.CountRows(t, db, `SELECT count(*) FROM stock_valuations WHERE variant_id=$1`, v.ID))
	})
	t.Run("storage errors", func(t *testing.T) {
		v := f.NewProductVariant(t, p)
		c, cancel := context.WithCancel(ctx)
		cancel()
		_, err := repo.GetValuation(c, org.ID, v.ID)
		require.Error(t, err)
		require.Error(t, repo.SaveValuation(c, org.ID, v.ID, "0.000000"))
	})
	t.Run("snapshot", func(t *testing.T) {
		v := f.NewProductVariant(t, p)
		m := domain.StockMovement{OrganizationID: org.ID, WarehouseID: w.ID, VariantID: v.ID, CreatedBy: actor.ID, Type: "sale", Quantity: 2, MovementValuation: domain.MovementValuation{UnitCost: "10.333333", ValueChange: "-20.666667", QuantityAfter: 1, InventoryValueAfter: "10.333333"}}
		created, err := repo.CreateMovement(ctx, m)
		require.NoError(t, err)
		require.Equal(t, m.MovementValuation, created.MovementValuation)
		got, err := repo.FindMovement(ctx, org.ID, created.ID)
		require.NoError(t, err)
		require.Equal(t, created, got)
	})
}

func TestStockRepository(t *testing.T) {
	db := testutil.NewTestDB(t)
	f := fixture.NewDatabase(db)
	ctx := t.Context()
	org, other, actor := f.NewOrganization(t), f.NewOrganization(t), f.NewPrincipal(t)
	p := f.NewProduct(t, org, actor)
	v := f.NewProductVariant(t, p)
	warehouses := warehouse.NewRepository(db)
	variants := variant.NewRepository(db)
	products := product.NewRepository(db)
	w, err := warehouses.Create(ctx, domain.Warehouse{OrganizationID: org.ID, Name: "Main"})
	require.NoError(t, err)
	repo := stock.NewRepository(db)
	tx := database.NewTransactionManager(db)
	m := domain.StockMovement{OrganizationID: org.ID, WarehouseID: w.ID, VariantID: v.ID, CreatedBy: actor.ID, Type: "purchase", Quantity: 5,
		MovementValuation: domain.MovementValuation{UnitCost: "10.000000", ValueChange: "50.000000", QuantityAfter: 5, InventoryValueAfter: "50.000000"}}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}
	t.Run("scoped locks", func(t *testing.T) {
		require.NoError(t, repo.LockWarehouse(ctx, org.ID, w.ID))
		require.NoError(t, repo.LockVariant(ctx, org.ID, v.ID))
		require.ErrorIs(t, repo.LockWarehouse(ctx, other.ID, w.ID), domain.ErrWarehouseNotFound)
		require.ErrorIs(t, repo.LockVariant(ctx, other.ID, v.ID), domain.ErrProductVariantNotFound)
	})
	t.Run("inactive variant and deleted parents", func(t *testing.T) {
		exec(`UPDATE product_variants SET status='inactive' WHERE id=$1`, v.ID)
		require.NoError(t, repo.LockVariant(ctx, org.ID, v.ID))
		exec(`UPDATE products SET deleted_at=now() WHERE id=$1`, p.ID)
		defer exec(`UPDATE products SET deleted_at=NULL WHERE id=$1`, p.ID)
		require.ErrorIs(t, repo.LockVariant(ctx, org.ID, v.ID), domain.ErrProductVariantNotFound)
	})
	t.Run("deleted warehouse and variant", func(t *testing.T) {
		exec(`UPDATE warehouses SET deleted_at=now() WHERE id=$1`, w.ID)
		defer exec(`UPDATE warehouses SET deleted_at=NULL WHERE id=$1`, w.ID)
		exec(`UPDATE product_variants SET deleted_at=now() WHERE id=$1`, v.ID)
		defer exec(`UPDATE product_variants SET deleted_at=NULL WHERE id=$1`, v.ID)
		require.ErrorIs(t, repo.LockWarehouse(ctx, org.ID, w.ID), domain.ErrWarehouseNotFound)
		require.ErrorIs(t, repo.LockVariant(ctx, org.ID, v.ID), domain.ErrProductVariantNotFound)
	})
	for _, kind := range []domain.StockMovementType{"purchase", "sale", "adjustment_increase", "adjustment_decrease"} {
		t.Run(string(kind), func(t *testing.T) {
			input := m
			input.Type = kind
			if input.Delta() < 0 {
				input.ValueChange = "-50.000000"
			}
			reason := "count"
			if kind == "adjustment_increase" || kind == "adjustment_decrease" {
				input.Reason = &reason
			}
			got, err := repo.CreateMovement(ctx, input)
			require.NoError(t, err)
			require.NotEmpty(t, got.ID)
			require.NotZero(t, got.CreatedAt)
			input.ID, input.CreatedAt = got.ID, got.CreatedAt
			require.Equal(t, input, got)
			var saved domain.StockMovement
			require.NoError(t, db.Get(&saved, `SELECT * FROM stock_movements WHERE id=$1`, got.ID))
			require.Equal(t, got, saved)
		})
	}
	insert := `INSERT INTO stock_movements(organization_id,warehouse_id,variant_id,created_by,type,quantity,reason) VALUES ($1,$2,$3,$4,$5,$6::bigint,$7)`
	for _, tc := range []struct {
		name, kind string
		qty        int
		reason     any
		code       string
	}{
		{"zero", "purchase", 0, nil, "23514"}, {"negative", "sale", -1, nil, "23514"}, {"unknown", "other", 1, nil, "23514"}, {"missing reason", "adjustment_decrease", 1, nil, "23514"}, {"blank reason", "adjustment_increase", 1, " \t", "23514"}, {"overflow", "purchase", math.MaxInt32 + 1, nil, "22003"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := db.Exec(insert, org.ID, w.ID, v.ID, actor.ID, tc.kind, tc.qty, tc.reason)
			require.ErrorContains(t, err, tc.code)
		})
	}
	t.Run("tenant constraints", func(t *testing.T) {
		foreign, err := warehouses.Create(ctx, domain.Warehouse{OrganizationID: other.ID, Name: "Other"})
		require.NoError(t, err)
		for _, id := range []string{org.ID, other.ID} {
			_, err := db.Exec(insert, id, foreign.ID, v.ID, actor.ID, "purchase", 1, nil)
			require.ErrorContains(t, err, "23503")
			_, err = db.Exec(`INSERT INTO warehouse_stocks(organization_id,warehouse_id,variant_id) VALUES ($1,$2,$3)`, id, foreign.ID, v.ID)
			require.ErrorContains(t, err, "23503")
		}
	})
	t.Run("balance upsert and exact depletion", func(t *testing.T) {
		defer exec(`DELETE FROM warehouse_stocks`)
		dec := func(n int) error { return repo.DecreaseWarehouseStock(ctx, org.ID, w.ID, v.ID, n) }
		require.ErrorIs(t, dec(1), domain.ErrInsufficientStock)
		for range 2 {
			require.NoError(t, repo.IncreaseWarehouseStock(ctx, org.ID, w.ID, v.ID, 5))
		}
		require.ErrorIs(t, dec(11), domain.ErrInsufficientStock)
		require.NoError(t, dec(10))
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM warehouse_stocks WHERE warehouse_id=$1 AND variant_id=$2 AND quantity=0`, w.ID, v.ID))
	})
	t.Run("capacity", func(t *testing.T) {
		defer exec(`DELETE FROM warehouse_stocks`)
		defer exec(`UPDATE product_variants SET stock=0`)
		require.NoError(t, repo.IncreaseWarehouseStock(ctx, org.ID, w.ID, v.ID, math.MaxInt32))
		require.ErrorIs(t, repo.IncreaseWarehouseStock(ctx, org.ID, w.ID, v.ID, 1), domain.ErrStockCapacityExceeded)
		require.NoError(t, repo.ApplyVariantStockChange(ctx, org.ID, v.ID, math.MaxInt32))
		require.ErrorIs(t, repo.ApplyVariantStockChange(ctx, org.ID, v.ID, 1), domain.ErrStockCapacityExceeded)
	})
	t.Run("concurrent changes across warehouses", func(t *testing.T) {
		second, err := warehouses.Create(ctx, domain.Warehouse{OrganizationID: org.ID, Name: "Second"})
		require.NoError(t, err)
		defer exec(`DELETE FROM warehouse_stocks`)
		defer exec(`UPDATE product_variants SET stock=0`)
		defer exec(`DELETE FROM stock_valuations WHERE variant_id=$1`, v.ID)
		apply := func(wid string, delta int) error {
			return tx.InTransaction(ctx, func(c context.Context) error {
				if err := repo.LockWarehouse(c, org.ID, wid); err != nil {
					return err
				}
				if err := repo.LockVariant(c, org.ID, v.ID); err != nil {
					return err
				}
				before, err := repo.GetValuation(c, org.ID, v.ID)
				if err != nil {
					return err
				}
				if delta > 0 {
					err = repo.IncreaseWarehouseStock(c, org.ID, wid, v.ID, delta)
				} else {
					err = repo.DecreaseWarehouseStock(c, org.ID, wid, v.ID, -delta)
				}
				if err != nil {
					return err
				}
				if err := repo.ApplyVariantStockChange(c, org.ID, v.ID, delta); err != nil {
					return err
				}
				return repo.SaveValuation(c, org.ID, v.ID, strconv.Itoa((before.Quantity+delta)*10))
			})
		}
		run := func(delta int, ids ...string) []error {
			start := make(chan struct{})
			results := make(chan error, len(ids))
			for _, id := range ids {
				go func() { <-start; results <- apply(id, delta) }()
			}
			close(start)
			var errs []error
			for range ids {
				errs = append(errs, <-results)
			}
			return errs
		}
		for _, err := range run(5, w.ID, w.ID, second.ID) {
			require.NoError(t, err)
		}
		require.Equal(t, 15, testutil.CountRows(t, db, `SELECT stock FROM product_variants WHERE id=$1`, v.ID))
		failures := 0
		for _, err := range run(-7, w.ID, w.ID) {
			if err != nil {
				require.ErrorIs(t, err, domain.ErrInsufficientStock)
				failures++
			}
		}
		require.Equal(t, 1, failures)
		require.Equal(t, 3, testutil.CountRows(t, db, `SELECT quantity FROM warehouse_stocks WHERE warehouse_id=$1`, w.ID))
		require.Equal(t, 5, testutil.CountRows(t, db, `SELECT quantity FROM warehouse_stocks WHERE warehouse_id=$1`, second.ID))
		after, err := repo.GetValuation(ctx, org.ID, v.ID)
		require.NoError(t, err)
		require.Equal(t, domain.StockValuation{Quantity: 8, InventoryValue: "80.000000"}, after)
		require.Equal(t, 8, testutil.CountRows(t, db, `SELECT stock FROM product_variants WHERE id=$1`, v.ID))
	})
	t.Run("storage errors", func(t *testing.T) {
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		assert.Error(t, repo.LockWarehouse(canceled, org.ID, w.ID))
		assert.Error(t, repo.LockVariant(canceled, org.ID, v.ID))
		assert.Error(t, repo.IncreaseWarehouseStock(canceled, org.ID, w.ID, v.ID, 1))
		assert.Error(t, repo.DecreaseWarehouseStock(canceled, org.ID, w.ID, v.ID, 1))
		assert.Error(t, repo.ApplyVariantStockChange(canceled, org.ID, v.ID, 1))
		_, err := repo.CreateMovement(canceled, m)
		assert.Error(t, err)
	})
	t.Run("transaction rollback", func(t *testing.T) {
		before := testutil.CountRows(t, db, `SELECT count(*) FROM stock_movements`)
		abort := errors.New("abort")
		err := tx.InTransaction(ctx, func(c context.Context) error {
			if err := repo.IncreaseWarehouseStock(c, org.ID, w.ID, v.ID, 5); err != nil {
				return err
			}
			if err := repo.ApplyVariantStockChange(c, org.ID, v.ID, 5); err != nil {
				return err
			}
			if _, err := repo.CreateMovement(c, m); err != nil {
				return err
			}
			var quantity, total, movements int
			err := database.ExecutorFor(c, db).QueryRowxContext(c, `SELECT quantity, stock, (SELECT count(*) FROM stock_movements) FROM warehouse_stocks s JOIN product_variants v ON v.id=s.variant_id WHERE s.warehouse_id=$1 AND v.id=$2`, w.ID, v.ID).Scan(&quantity, &total, &movements)
			if err != nil {
				return err
			}
			assert.Equal(t, 5, quantity)
			assert.Equal(t, 5, total)
			assert.Equal(t, before+1, movements)
			return abort
		})
		require.ErrorIs(t, err, abort)
		require.Zero(t, testutil.CountRows(t, db, `SELECT count(*) FROM warehouse_stocks`))
		require.Zero(t, testutil.CountRows(t, db, `SELECT stock FROM product_variants WHERE id=$1`, v.ID))
		require.Equal(t, before, testutil.CountRows(t, db, `SELECT count(*) FROM stock_movements`))
	})
	exec(`UPDATE product_variants SET stock=5 WHERE id=$1`, v.ID)
	exec(`INSERT INTO warehouse_stocks(organization_id,warehouse_id,variant_id,quantity) VALUES ($1,$2,$3,5)`, org.ID, w.ID, v.ID)
	t.Run("aggregate arithmetic", func(t *testing.T) {
		require.NoError(t, repo.ApplyVariantStockChange(ctx, org.ID, v.ID, -3))
		require.Equal(t, 2, testutil.CountRows(t, db, `SELECT stock FROM product_variants WHERE id=$1`, v.ID))
		require.NoError(t, repo.ApplyVariantStockChange(ctx, org.ID, v.ID, 3))
		require.Equal(t, 5, testutil.CountRows(t, db, `SELECT stock FROM product_variants WHERE id=$1`, v.ID))
	})
	t.Run("stock prevents soft deletion", func(t *testing.T) {
		assert.ErrorIs(t, warehouses.SoftDelete(ctx, org.ID, w.ID), domain.ErrStockConflict)
		assert.ErrorIs(t, variants.SoftDelete(ctx, org.ID, p.ID, v.ID), domain.ErrStockConflict)
		_, err := variants.SoftDeleteByProduct(ctx, org.ID, p.ID)
		require.ErrorIs(t, err, domain.ErrStockConflict)
	})
	exec(`UPDATE warehouse_stocks SET quantity=0`)
	exec(`UPDATE product_variants SET stock=0,deleted_at=NULL`)
	exec(`UPDATE warehouses SET deleted_at=NULL`)
	exec(insert, org.ID, w.ID, v.ID, actor.ID, "purchase", 1, nil)
	exec(insert, org.ID, w.ID, v.ID, actor.ID, "sale", 1, nil)
	t.Run("history prevents permanent deletion", func(t *testing.T) {
		require.NoError(t, warehouses.SoftDelete(ctx, org.ID, w.ID))
		require.NoError(t, variants.SoftDelete(ctx, org.ID, p.ID, v.ID))
		require.NoError(t, products.SoftDelete(ctx, org.ID, p.ID))
		assert.ErrorIs(t, warehouses.PermanentDelete(ctx, org.ID, w.ID), domain.ErrStockConflict)
		assert.ErrorIs(t, variants.PermanentDelete(ctx, org.ID, p.ID, v.ID), domain.ErrStockConflict)
		require.ErrorIs(t, products.PermanentDelete(ctx, org.ID, p.ID), domain.ErrStockConflict)
	})
}
