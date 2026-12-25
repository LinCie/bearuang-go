//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/inventory/stock"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/httpx"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func withUnitCost(payload string, cost int64) string {
	return strings.TrimSuffix(payload, "}") + fmt.Sprintf(`,"unit_cost":%d}`, cost)
}

func TestStockBalances(t *testing.T) {
	server, db := testutil.NewTestServer(t)
	client := server.Client()
	user := testutil.NewRegisteredUser(t, client, server.URL)
	org := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Inventory","slug":"inventory"}`)
	other := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
	f := fixture.NewDatabase(db)
	variant := func(o domain.Organization) domain.ProductVariant {
		return f.NewProductVariant(t, f.NewProduct(t, o, domain.Principal{ID: user.ID}))
	}
	v, v2, fv := variant(org), variant(org), variant(other)
	base := server.URL + "/v1"
	warehouse := func(id string) string { return base + "/warehouses/" + id + "/stocks" }
	breakdown := func(product, id string) string { return base + "/products/" + product + "/variants/" + id + "/stocks" }
	path := breakdown(v.ProductID, v.ID)
	get := func(t *testing.T, url string) *http.Response {
		t.Helper()
		return testutil.DoJSON(t, client, "GET", url, nil, user.SessionCookie, org.ID)
	}
	type W = stock.WarehouseStockItem
	type V = stock.VariantStockItem
	check := func(t *testing.T, url string, meta pagination.Metadata, want any) {
		t.Helper()
		res := get(t, url)
		defer res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		var page struct {
			Data       json.RawMessage     `json:"data"`
			Pagination pagination.Metadata `json:"pagination"`
		}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&page))
		require.Equal(t, meta, page.Pagination)
		data, err := json.Marshal(want)
		require.NoError(t, err)
		require.JSONEq(t, string(data), string(page.Data))
	}
	empty := pagination.Metadata{Limit: 20}
	t.Run("no warehouses", func(t *testing.T) { check(t, path, empty, []V{}) })
	a := createWarehouse(t, server, user, org, `{"name":"Main"}`).ID
	b := createWarehouse(t, server, user, org, `{"name":"North"}`).ID
	foreign := createWarehouse(t, server, user, other, `{"name":"Foreign"}`).ID
	_, err := db.Exec(`UPDATE product_variants SET status='inactive' WHERE id=$1`, v.ID)
	require.NoError(t, err)
	move := func(orgID, w, id, kind string, qty int) stock.StockMovementResponse {
		t.Helper()
		body := fmt.Sprintf(`{"warehouse_id":%q,"variant_id":%q,"type":%q,"quantity":%d,"reason":"count"}`, w, id, kind, qty)
		if kind == "purchase" {
			body = withUnitCost(body, 10)
		}
		res := testutil.DoJSON(t, client, "POST", base+"/stock-movements", []byte(body), user.SessionCookie, orgID)
		require.Equal(t, 201, res.StatusCode)
		var m stock.StockMovementResponse
		testutil.DecodeData(t, res, &m)
		return m
	}
	move(other.ID, foreign, fv.ID, "purchase", 8)
	snapshot := func() []int {
		return []int{
			testutil.CountRows(t, db, `SELECT count(*) FROM audit_logs`), testutil.CountRows(t, db, `SELECT count(*) FROM stock_movements`),
			testutil.CountRows(t, db, `SELECT count(*) FROM warehouse_stocks`), testutil.CountRows(t, db, `SELECT COALESCE(sum(stock),0) FROM product_variants`),
			testutil.CountRows(t, db, `SELECT COALESCE(sum(quantity),0) FROM warehouse_stocks WHERE warehouse_id=$1`, a), testutil.CountRows(t, db, `SELECT COALESCE(sum(quantity),0) FROM warehouse_stocks WHERE warehouse_id=$1`, b),
		}
	}
	item := func(v domain.ProductVariant, qty int) W {
		return W{ProductID: v.ProductID, ProductName: "Coffee", VariantID: v.ID, VariantName: v.Name, SKU: v.SKU, Quantity: qty}
	}
	for _, step := range []struct {
		name, w, kind    string
		qty, main, north int
	}{
		{"new", "", "", 0, 0, 0}, {"receipt", a, "purchase", 10, 10, 0}, {"second receipt", b, "purchase", 5, 10, 5}, {"sale", a, "sale", 3, 7, 5},
		{"increase", b, "adjustment_increase", 2, 7, 7}, {"deplete", a, "adjustment_decrease", 7, 0, 7}, {"restock", a, "purchase", 4, 4, 7},
	} {
		if step.kind != "" {
			move(org.ID, step.w, v.ID, step.kind, step.qty)
		}
		before := snapshot()
		for w, qty := range map[string]int{a: step.main, b: step.north} {
			t.Run(step.name+"/"+w, func(t *testing.T) {
				want := []W{}
				if qty > 0 {
					want = append(want, item(v, qty))
				}
				check(t, warehouse(w), pagination.Metadata{Limit: 20, Total: int64(len(want))}, want)
			})
		}
		t.Run(step.name+"/breakdown", func(t *testing.T) {
			check(t, path, pagination.Metadata{Limit: 20, Total: 2}, []V{{WarehouseID: a, WarehouseName: "Main", Quantity: step.main}, {WarehouseID: b, WarehouseName: "North", Quantity: step.north}})
		})
		t.Run(step.name+"/reconcile", func(t *testing.T) {
			res := get(t, strings.TrimSuffix(path, "stocks"))
			require.Equal(t, 200, res.StatusCode)
			var catalogue struct {
				Stock int `json:"stock"`
			}
			testutil.DecodeData(t, res, &catalogue)
			require.Equal(t, step.main+step.north, catalogue.Stock)
			sum := 0
			for offset := 0; offset < 2; offset++ {
				res := get(t, fmt.Sprintf("%s?limit=1&offset=%d", path, offset))
				defer res.Body.Close()
				require.Equal(t, 200, res.StatusCode)
				var page httpx.DataWithPaginationResponse[V]
				require.NoError(t, json.NewDecoder(res.Body).Decode(&page))
				require.Equal(t, pagination.Metadata{Limit: 1, Offset: offset, Total: 2}, page.Pagination)
				require.Len(t, page.Data, 1)
				sum += page.Data[0].Quantity
			}
			require.Equal(t, catalogue.Stock, sum)
		})
		require.Equal(t, before, snapshot())
	}
	move(org.ID, a, v2.ID, "purchase", 6)
	items := []W{item(v, 4), item(v2, 6)}
	if v.ID > v2.ID {
		items[0], items[1] = items[1], items[0]
	}
	t.Run("multiple variants", func(t *testing.T) { check(t, warehouse(a), pagination.Metadata{Limit: 20, Total: 2}, items) })
	t.Run("warehouse page", func(t *testing.T) {
		check(t, warehouse(a)+"?limit=1&offset=1", pagination.Metadata{Limit: 1, Offset: 1, Total: 2}, items[1:])
	})
	t.Run("other variant", func(t *testing.T) {
		check(t, breakdown(v2.ProductID, v2.ID), pagination.Metadata{Limit: 20, Total: 2}, []V{{WarehouseID: a, WarehouseName: "Main", Quantity: 6}, {WarehouseID: b, WarehouseName: "North"}})
	})
	status := func(t *testing.T, url string, want int) {
		t.Helper()
		res := get(t, url)
		testutil.CloseResponse(t, res)
		require.Equal(t, want, res.StatusCode)
	}
	for name, url := range map[string]string{"warehouse": warehouse(a), "variant": path} {
		t.Run(name+"/past end", func(t *testing.T) {
			check(t, url+"?offset=3", pagination.Metadata{Limit: 20, Offset: 3, Total: 2}, []V{})
		})
		for _, query := range []string{"?limit=0", "?limit=-1", "?limit=101", "?limit=x", "?offset=-1", "?offset=x", "?search=coffee"} {
			t.Run(name+query, func(t *testing.T) { status(t, url+query, 400) })
		}
		t.Run(name+"/unauthenticated", func(t *testing.T) {
			res := testutil.DoJSON(t, client, "GET", url, nil, nil, org.ID)
			testutil.CloseResponse(t, res)
			require.Equal(t, 401, res.StatusCode)
		})
		t.Run(name+"/missing organization", func(t *testing.T) {
			res := testutil.DoJSON(t, client, "GET", url, nil, user.SessionCookie, "")
			testutil.CloseResponse(t, res)
			require.Equal(t, 400, res.StatusCode)
		})
	}
	for url, code := range map[string]int{
		warehouse("bad"): 400, breakdown("bad", v.ID): 400, breakdown(v.ProductID, "bad"): 400,
		warehouse(v.ID): 404, warehouse(foreign): 404, breakdown(a, v.ID): 404, breakdown(v.ProductID, a): 404,
		breakdown(v2.ProductID, v.ID): 404, breakdown(fv.ProductID, fv.ID): 404, breakdown(fv.ProductID, v.ID): 404, breakdown(v.ProductID, fv.ID): 404,
	} {
		t.Run(strings.TrimPrefix(url, base), func(t *testing.T) { status(t, url, code) })
	}
	for _, target := range []string{"warehouse", "product", "variant"} {
		entry := variant(org)
		w := createWarehouse(t, server, user, org, fmt.Sprintf(`{"name":%q}`, target)).ID
		receipt := move(org.ID, w, entry.ID, "purchase", 1)
		move(org.ID, w, entry.ID, "sale", 1)
		url := base + "/products/" + entry.ProductID
		current := breakdown(entry.ProductID, entry.ID)
		if target == "warehouse" {
			url = base + "/warehouses/" + w
			current = warehouse(w)
		} else if target == "variant" {
			url += "/variants/" + entry.ID
		}
		res := testutil.DoJSON(t, client, "DELETE", url+"/", nil, user.SessionCookie, org.ID)
		testutil.CloseResponse(t, res)
		require.Equal(t, 204, res.StatusCode)
		t.Run("deleted/"+target, func(t *testing.T) { status(t, current, 404) })
		t.Run("history/"+target, func(t *testing.T) { status(t, base+"/stock-movements/"+receipt.ID, 200) })
		if target == "warehouse" {
			t.Run("exclude deleted warehouse", func(t *testing.T) {
				check(t, breakdown(entry.ProductID, entry.ID), pagination.Metadata{Limit: 20, Total: 2}, []V{{WarehouseID: a, WarehouseName: "Main"}, {WarehouseID: b, WarehouseName: "North"}})
			})
		}
	}
}

func TestStockHistory(t *testing.T) {
	server, db := testutil.NewTestServer(t)
	client := server.Client()
	user := testutil.NewRegisteredUser(t, client, server.URL)
	org := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Inventory","slug":"inventory"}`)
	other := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
	a := createWarehouse(t, server, user, org, `{"name":"A"}`).ID
	b := createWarehouse(t, server, user, org, `{"name":"B"}`).ID
	foreign := createWarehouse(t, server, user, other, `{"name":"Foreign"}`).ID
	f := fixture.NewDatabase(db)
	variant := func(o domain.Organization) domain.ProductVariant {
		return f.NewProductVariant(t, f.NewProduct(t, o, domain.Principal{ID: user.ID}))
	}
	v, v2, fv := variant(org), variant(org), variant(other)
	endpoint := server.URL + "/v1/stock-movements"
	type movement = stock.StockMovementResponse
	add := func(t *testing.T, orgID, w, id, kind string) movement {
		t.Helper()
		reason := ""
		if strings.HasPrefix(kind, "adjustment") {
			reason = `,"reason":"count"`
		}
		body := fmt.Sprintf(`{"warehouse_id":%q,"variant_id":%q,"type":%q,"quantity":2%s}`, w, id, kind, reason)
		if kind == "purchase" || kind == "adjustment_increase" {
			body = withUnitCost(body, 10)
		}
		res := testutil.DoJSON(t, client, "POST", endpoint, []byte(body), user.SessionCookie, orgID)
		require.Equal(t, 201, res.StatusCode)
		var m movement
		testutil.DecodeData(t, res, &m)
		require.NotEmpty(t, m.ID)
		return m
	}
	purchase := add(t, org.ID, a, v.ID, "purchase")
	inc := add(t, org.ID, b, v2.ID, "adjustment_increase")
	sale := add(t, org.ID, a, v.ID, "sale")
	dec := add(t, org.ID, b, v2.ID, "adjustment_decrease")
	outside := add(t, other.ID, foreign, fv.ID, "purchase")
	list := func(t *testing.T, query string, meta pagination.Metadata, want []movement) {
		t.Helper()
		res := testutil.DoJSON(t, client, "GET", endpoint+query, nil, user.SessionCookie, org.ID)
		defer res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		var page httpx.DataWithPaginationResponse[movement]
		require.NoError(t, json.NewDecoder(res.Body).Decode(&page))
		require.Equal(t, meta, page.Pagination)
		require.Equal(t, want, page.Data)
	}
	detail := func(t *testing.T, want movement) {
		t.Helper()
		res := testutil.DoJSON(t, client, "GET", endpoint+"/"+want.ID, nil, user.SessionCookie, org.ID)
		defer res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		var got movement
		testutil.DecodeData(t, res, &got)
		require.Equal(t, want, got)
	}
	audits := testutil.CountRows(t, db, `SELECT count(*) FROM audit_logs`)
	for query, want := range map[string][]movement{"": {dec, sale, inc, purchase}, "?warehouse_id=" + a: {sale, purchase}, "?variant_id=" + v2.ID: {dec, inc}, "?type=purchase": {purchase}, "?type=sale": {sale}, "?type=adjustment_increase": {inc}, "?type=adjustment_decrease": {dec}, "?warehouse_id=" + a + "&variant_id=" + v.ID + "&type=sale": {sale}, "?warehouse_id=" + b + "&variant_id=" + v.ID + "&type=sale": {}, "?warehouse_id=" + foreign: {}, "?variant_id=" + fv.ID: {}, "?variant_id=" + a: {}} {
		t.Run("list"+query, func(t *testing.T) { list(t, query, pagination.Metadata{Limit: 20, Total: int64(len(want))}, want) })
	}
	t.Run("filtered page", func(t *testing.T) {
		list(t, "?warehouse_id="+a+"&limit=1&offset=1", pagination.Metadata{Limit: 1, Offset: 1, Total: 2}, []movement{purchase})
	})
	for _, m := range []movement{purchase, inc} {
		t.Run("detail/"+string(m.Type), func(t *testing.T) { detail(t, m) })
	}
	for path, status := range map[string]int{"/" + outside.ID: 404, "/" + a: 404, "/bad": 400, "?warehouse_id=bad": 400, "?variant_id=bad": 400, "?type=other": 400, "?limit=0": 400, "?offset=-1": 400, "?search=count": 400} {
		t.Run(path, func(t *testing.T) {
			res := testutil.DoJSON(t, client, "GET", endpoint+path, nil, user.SessionCookie, org.ID)
			testutil.CloseResponse(t, res)
			require.Equal(t, status, res.StatusCode)
		})
	}
	for _, path := range []string{"", "/" + purchase.ID} {
		t.Run("access"+path, func(t *testing.T) {
			res := testutil.DoJSON(t, client, "GET", endpoint+path, nil, nil, org.ID)
			testutil.CloseResponse(t, res)
			require.Equal(t, 401, res.StatusCode)
			res = testutil.DoJSON(t, client, "GET", endpoint+path, nil, user.SessionCookie, "")
			testutil.CloseResponse(t, res)
			require.Equal(t, 400, res.StatusCode)
		})
	}
	require.Equal(t, audits, testutil.CountRows(t, db, `SELECT count(*) FROM audit_logs`))
	require.Equal(t, 4, testutil.CountRows(t, db, `SELECT count(*) FROM stock_movements WHERE organization_id=$1`, org.ID))
	require.Zero(t, testutil.CountRows(t, db, `SELECT count(*) FROM warehouse_stocks WHERE organization_id=$1 AND quantity<>0`, org.ID))
	require.Zero(t, testutil.CountRows(t, db, `SELECT count(*) FROM product_variants WHERE organization_id=$1 AND stock<>0`, org.ID))
	for _, target := range []string{"warehouse", "product", "variant"} {
		t.Run("deleted/"+target, func(t *testing.T) {
			item := variant(org)
			w := createWarehouse(t, server, user, org, fmt.Sprintf(`{"name":%q}`, target)).ID
			receipt := add(t, org.ID, w, item.ID, "purchase")
			sold := add(t, org.ID, w, item.ID, "sale")
			path := "/products/" + item.ProductID
			if target == "warehouse" {
				path = "/warehouses/" + w
			} else if target == "variant" {
				path += "/variants/" + item.ID
			}
			res := testutil.DoJSON(t, client, "DELETE", server.URL+"/v1"+path+"/", nil, user.SessionCookie, org.ID)
			testutil.CloseResponse(t, res)
			require.Equal(t, 204, res.StatusCode)
			t.Run("list", func(t *testing.T) {
				list(t, "?warehouse_id="+w+"&variant_id="+item.ID, pagination.Metadata{Limit: 20, Total: 2}, []movement{sold, receipt})
			})
			t.Run("detail", func(t *testing.T) { detail(t, receipt) })
		})
	}
}

func TestStock(t *testing.T) {
	server, db := testutil.NewTestServer(t)
	client := server.Client()
	user := testutil.NewRegisteredUser(t, client, server.URL)
	org := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Inventory","slug":"inventory"}`)
	other := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
	a := createWarehouse(t, server, user, org, `{"name":"A"}`).ID
	b := createWarehouse(t, server, user, org, `{"name":"B"}`).ID
	foreign := createWarehouse(t, server, user, other, `{"name":"Foreign"}`).ID
	f := fixture.NewDatabase(db)
	newVariant := func(t *testing.T, o domain.Organization) domain.ProductVariant {
		return f.NewProductVariant(t, f.NewProduct(t, o, domain.Principal{ID: user.ID}))
	}
	url := server.URL + "/v1"
	const endpoint = "/stock-movements"
	rawBody := func(w, v, kind string, n int) string {
		return fmt.Sprintf(`{"warehouse_id":%q,"variant_id":%q,"type":%q,"quantity":%d,"reason":"count"}`, w, v, kind, n)
	}
	body := func(w, v, kind string, n int) string {
		payload := rawBody(w, v, kind, n)
		if kind == "purchase" {
			return withUnitCost(payload, 10)
		}
		return payload
	}
	request := func(t *testing.T, method, path, payload string, want int) {
		t.Helper()
		res := testutil.DoJSON(t, client, method, url+path, []byte(payload), user.SessionCookie, org.ID)
		testutil.CloseResponse(t, res)
		require.Equal(t, want, res.StatusCode)
	}
	move := func(t *testing.T, w, v, kind string, n, want int) {
		t.Helper()
		request(t, "POST", endpoint, body(w, v, kind, n), want)
	}
	check := func(t *testing.T, v string, total, count int) {
		t.Helper()
		require.Equal(t, total, testutil.CountRows(t, db, `SELECT stock FROM product_variants WHERE id=$1`, v))
		require.Equal(t, total, testutil.CountRows(t, db, `SELECT COALESCE(sum(quantity),0) FROM warehouse_stocks WHERE variant_id=$1`, v))
		require.Zero(t, testutil.CountRows(t, db, `WITH ledger AS (SELECT warehouse_id, sum(CASE WHEN type IN ('purchase','adjustment_increase') THEN quantity ELSE -quantity END) AS balance FROM stock_movements WHERE variant_id=$1 GROUP BY warehouse_id) SELECT count(*) FROM ledger FULL JOIN (SELECT * FROM warehouse_stocks WHERE variant_id=$1) s USING (warehouse_id) WHERE ledger.balance IS DISTINCT FROM s.quantity`, v))
		require.Equal(t, count, testutil.CountRows(t, db, `SELECT count(*) FROM stock_movements WHERE variant_id=$1`, v))
		require.Equal(t, count, testutil.CountRows(t, db, `SELECT count(*) FROM stock_movements m JOIN audit_logs l ON l.entity_id=m.id WHERE m.variant_id=$1 AND m.created_by=$2 AND l.actor_id=$2 AND l.module=$3 AND l.action=$4`, v, user.ID, domain.AuditModuleInventoryStockMovement, domain.AuditActionCreate))
	}
	value := func(t *testing.T, v, want string) {
		t.Helper()
		var got string
		require.NoError(t, db.Get(&got, `SELECT inventory_value::text FROM stock_valuations WHERE organization_id=$1 AND variant_id=$2`, org.ID, v))
		require.Equal(t, want, got)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM stock_valuations WHERE variant_id=$1 AND inventory_value=(SELECT sum(value_change) FROM stock_movements WHERE variant_id=$1)`, v))
	}
	t.Run("pooled WAC history depletion and restock", func(t *testing.T) {
		v := newVariant(t, org).ID
		move(t, a, v, "purchase", 2, 201)
		request(t, "POST", endpoint, withUnitCost(rawBody(b, v, "purchase", 1), 11), 201)
		value(t, v, "31.000000")
		move(t, a, v, "sale", 2, 201)
		value(t, v, "10.333333")
		move(t, b, v, "adjustment_increase", 1, 201)
		value(t, v, "20.666666")
		move(t, b, v, "adjustment_decrease", 2, 201)
		value(t, v, "0.000000")
		move(t, b, v, "purchase", 3, 201)
		value(t, v, "30.000000")
		check(t, v, 3, 6)
		require.Equal(t, 1, testutil.CountRows(t, db, `SELECT count(*) FROM stock_movements WHERE variant_id=$1 AND type='sale' AND unit_cost=10.333333 AND value_change=-20.666667 AND quantity_after=1 AND inventory_value_after=10.333333`, v))
	})
	t.Run("cost rules", func(t *testing.T) {
		v := newVariant(t, org).ID
		opening := body(a, v, "adjustment_increase", 1)
		request(t, "POST", endpoint, rawBody(a, v, "purchase", 1), 400)
		request(t, "POST", endpoint, opening, 400)
		check(t, v, 0, 0)
		request(t, "POST", endpoint, withUnitCost(opening, 0), 201)
		request(t, "POST", endpoint, withUnitCost(opening, 1), 400)
		request(t, "POST", endpoint, withUnitCost(body(a, v, "sale", 1), 1), 400)
		request(t, "POST", endpoint, withUnitCost(rawBody(a, v, "purchase", 1), 0), 201)
		check(t, v, 2, 2)
		value(t, v, "0.000000")
	})
	t.Run("maximum cost and quantity", func(t *testing.T) {
		v := newVariant(t, org).ID
		request(t, "POST", endpoint, withUnitCost(rawBody(a, v, "purchase", math.MaxInt32), math.MaxInt64), 201)
		value(t, v, "19807040619342712359383728129.000000")
	})
	t.Run("missing valuation fails closed", func(t *testing.T) {
		v := newVariant(t, org).ID
		move(t, a, v, "purchase", 2, 201)
		_, err := db.Exec(`DELETE FROM stock_valuations WHERE variant_id=$1`, v)
		require.NoError(t, err)
		move(t, a, v, "sale", 1, 500)
		check(t, v, 2, 1)
	})
	t.Run("valuation failure rolls back", func(t *testing.T) {
		v := newVariant(t, org).ID
		_, err := db.Exec(`ALTER TABLE stock_valuations ADD CONSTRAINT reject_value CHECK (inventory_value=0) NOT VALID`)
		require.NoError(t, err)
		defer func() {
			_, err := db.Exec(`ALTER TABLE stock_valuations DROP CONSTRAINT reject_value`)
			require.NoError(t, err)
		}()
		move(t, a, v, "purchase", 1, 500)
		check(t, v, 0, 0)
		require.Zero(t, testutil.CountRows(t, db, `SELECT count(*) FROM stock_valuations WHERE variant_id=$1`, v))
	})
	t.Run("warehouse isolation and reconciliation", func(t *testing.T) {
		v := newVariant(t, org).ID
		move(t, a, v, "sale", 1, 409)
		check(t, v, 0, 0)
		move(t, a, v, "purchase", 10, 201)
		move(t, a, v, "purchase", 2, 201)
		move(t, b, v, "adjustment_increase", 20, 201)
		move(t, a, v, "sale", 13, 409)
		move(t, a, v, "adjustment_decrease", 13, 409)
		check(t, v, 32, 3)
		value(t, v, "320.000000")
		move(t, a, v, "sale", 12, 201)
		move(t, b, v, "adjustment_decrease", 4, 201)
		check(t, v, 16, 5)
		require.Zero(t, testutil.CountRows(t, db, `SELECT quantity FROM warehouse_stocks WHERE warehouse_id=$1 AND variant_id=$2`, a, v))
	})
	t.Run("organization and authentication", func(t *testing.T) {
		v := newVariant(t, org).ID
		fv := newVariant(t, other).ID
		res := testutil.DoJSON(t, client, "POST", url+endpoint, []byte(body(a, v, "purchase", 1)), nil, org.ID)
		testutil.CloseResponse(t, res)
		require.Equal(t, 401, res.StatusCode)
		move(t, foreign, v, "purchase", 1, 404)
		move(t, a, fv, "purchase", 1, 404)
		move(t, v, v, "purchase", 1, 404)
		move(t, a, a, "purchase", 1, 404)
		check(t, v, 0, 0)
		check(t, fv, 0, 0)
		require.Zero(t, testutil.CountRows(t, db, `SELECT count(*) FROM stock_valuations WHERE variant_id IN ($1,$2)`, v, fv))
	})
	t.Run("capacity rollback", func(t *testing.T) {
		v := newVariant(t, org).ID
		move(t, a, v, "purchase", math.MaxInt32, 201)
		move(t, b, v, "purchase", 1, 409)
		move(t, a, v, "purchase", 1, 409)
		check(t, v, math.MaxInt32, 1)
		value(t, v, "21474836470.000000")
	})
	t.Run("late failure rolls back all changes", func(t *testing.T) {
		v := newVariant(t, org).ID
		_, err := db.Exec(`ALTER TABLE audit_logs ADD CONSTRAINT reject_movement CHECK (module <> 'inventory.stock_movement') NOT VALID`)
		require.NoError(t, err)
		defer func() {
			_, err := db.Exec(`ALTER TABLE audit_logs DROP CONSTRAINT reject_movement`)
			require.NoError(t, err)
		}()
		move(t, a, v, "purchase", 1, 500)
		require.Zero(t, testutil.CountRows(t, db, `SELECT count(*) FROM stock_valuations WHERE variant_id=$1`, v))
		check(t, v, 0, 0)
	})
	t.Run("catalogue writes cannot supply stock", func(t *testing.T) {
		v := newVariant(t, org)
		path := "/products/" + v.ProductID + "/variants/"
		payload := `{"name":"Item","sku":"direct","stock":5,"status":"active"}`
		t.Run("nested", func(t *testing.T) {
			request(t, "POST", "/products/", `{"name":"Tea","description":"tea","variants":[`+payload+`]}`, 400)
		})
		t.Run("create", func(t *testing.T) { request(t, "POST", path, strings.Replace(payload, "direct", "new-item", 1), 400) })
		t.Run("update", func(t *testing.T) {
			request(t, "PATCH", path+v.ID+"/", strings.Replace(payload, "direct", "changed-item", 1), 400)
		})
		check(t, v.ID, 0, 0)
	})
	t.Run("catalogue reads aggregate and preserves stock", func(t *testing.T) {
		p := createProductWithVariants(t, server, user, org)
		require.Len(t, p.Variants, 2)
		v := p.Variants[0]
		require.Zero(t, v.Stock)
		require.Zero(t, p.Variants[1].Stock)
		move(t, a, v.ID, "purchase", 3, 201)
		move(t, b, v.ID, "purchase", 4, 201)
		path := "/products/" + p.ID + "/variants/" + v.ID + "/"
		request(t, "PATCH", path, `{"name":"Updated","sku":"updated","price":123,"status":"inactive"}`, 200)
		check(t, v.ID, 7, 2)
		move(t, a, v.ID, "sale", 1, 201)
		var got struct {
			Stock int `json:"stock"`
		}
		testutil.DecodeData(t, testutil.DoJSON(t, client, "GET", url+path, nil, user.SessionCookie, org.ID), &got)
		require.Equal(t, 6, got.Stock)
		testutil.DecodeData(t, testutil.DoJSON(t, client, "GET", url+"/products/"+p.ID+"/", nil, user.SessionCookie, org.ID), &p)
		stocks := map[string]int{}
		for _, item := range p.Variants {
			stocks[item.ID] = item.Stock
		}
		require.Equal(t, 6, stocks[v.ID])
	})
	for _, target := range []string{"warehouse", "variant", "product"} {
		t.Run(target+" lifecycle", func(t *testing.T) {
			v := newVariant(t, org)
			w := createWarehouse(t, server, user, org, fmt.Sprintf(`{"name":%q}`, target)).ID
			path := "/products/" + v.ProductID
			if target == "warehouse" {
				path = "/warehouses/" + w
			} else if target == "variant" {
				path += "/variants/" + v.ID
			}
			request(t, "POST", endpoint, withUnitCost(body(w, v.ID, "adjustment_increase", 5), 10), 201)
			request(t, "DELETE", path+"/", "", 409)
			move(t, w, v.ID, "sale", 5, 201)
			request(t, "DELETE", path+"/", "", 204)
			move(t, w, v.ID, "purchase", 1, 404)
			request(t, "DELETE", path+"/permanent", "", 409)
			check(t, v.ID, 0, 2)
		})
	}
	race := func(t *testing.T, requests ...*http.Request) []int {
		t.Helper()
		start := make(chan struct{})
		results := make(chan int, len(requests))
		for _, req := range requests {
			req.AddCookie(user.SessionCookie)
			req.Header.Set("X-Organization-ID", org.ID)
			req.Header.Set("Content-Type", "application/json")
			go func() {
				<-start
				resp, err := client.Do(req)
				if err != nil {
					results <- 0
					return
				}
				resp.Body.Close()
				results <- resp.StatusCode
			}()
		}
		close(start)
		var statuses []int
		for range requests {
			statuses = append(statuses, <-results)
		}
		return statuses
	}
	post := func(t *testing.T, w, v, kind string, n int) *http.Request {
		req, err := http.NewRequest("POST", url+endpoint, strings.NewReader(body(w, v, kind, n)))
		require.NoError(t, err)
		return req
	}
	t.Run("concurrent receipts and sales", func(t *testing.T) {
		v := newVariant(t, org).ID
		require.ElementsMatch(t, []int{201, 201, 201}, race(t, post(t, a, v, "purchase", 5), post(t, a, v, "purchase", 5), post(t, b, v, "purchase", 10)))
		check(t, v, 20, 3)
		require.ElementsMatch(t, []int{201, 409}, race(t, post(t, a, v, "sale", 7), post(t, a, v, "sale", 7)))
		check(t, v, 13, 4)
		value(t, v, "130.000000")
	})
	t.Run("deletion races receipt", func(t *testing.T) {
		v := newVariant(t, org)
		w := createWarehouse(t, server, user, org, `{"name":"Race"}`).ID
		del, err := http.NewRequest("DELETE", url+"/warehouses/"+w+"/", nil)
		require.NoError(t, err)
		statuses := race(t, del, post(t, w, v.ID, "purchase", 1))
		if testutil.CountRows(t, db, `SELECT count(*) FROM warehouses WHERE id=$1 AND deleted_at IS NULL`, w) == 1 {
			require.ElementsMatch(t, []int{201, 409}, statuses)
			check(t, v.ID, 1, 1)
		} else {
			require.ElementsMatch(t, []int{204, 404}, statuses)
			check(t, v.ID, 0, 0)
		}
	})
}
