package stock_test

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/inventory/stock"
	"bearuang/internal/module/inventory/stock/mock"
	"bearuang/internal/pagination"
	"bearuang/tests/testutil"
	"github.com/go-chi/chi/v5"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestStockBalanceHandler(t *testing.T) {
	m := movement()
	productID := "019d0000-0000-7000-8000-000000000003"
	warehousePath := "/warehouses/" + m.WarehouseID + "/stocks"
	variantPath := "/products/" + productID + "/variants/" + m.VariantID + "/stocks"
	get := func(svc stock.Service, org, path string) *httptest.ResponseRecorder {
		h := stock.NewHandler(svc)
		r := chi.NewRouter()
		r.Get("/warehouses/{id}/stocks", h.ListWarehouseStocks)
		r.Get("/products/{productID}/variants/{id}/stocks", h.ListVariantStocks)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, testutil.WithCatalogueContext(httptest.NewRequest("GET", path, nil), org, "user"))
		return w
	}
	for _, path := range []string{strings.Replace(warehousePath, m.WarehouseID, "bad", 1), strings.Replace(variantPath, productID, "bad", 1), strings.Replace(variantPath, m.VariantID, "bad", 1)} {
		t.Run(path, func(t *testing.T) {
			require.Equal(t, 400, get(mock.NewMockService(gomock.NewController(t)), "org", path).Code)
		})
	}
	for name, path := range map[string]string{"warehouse": warehousePath, "variant": variantPath} {
		t.Run(name, func(t *testing.T) {
			for _, query := range []string{"?limit=0", "?limit=-1", "?limit=101", "?limit=x", "?offset=-1", "?offset=x", "?search=coffee", "missing organization"} {
				t.Run(query, func(t *testing.T) {
					org, url := "org", path+query
					if query == "missing organization" {
						org, url = "", path
					}
					require.Equal(t, 400, get(mock.NewMockService(gomock.NewController(t)), org, url).Code)
				})
			}
			missing := domain.ErrWarehouseNotFound
			if name == "variant" {
				missing = domain.ErrProductVariantNotFound
			}
			for _, tc := range []struct {
				name, query   string
				limit, offset int
				total         int64
				err           error
				status        int
			}{
				{"default", "", 20, 0, 1, nil, 200}, {"page", "?limit=1&offset=2", 1, 2, 4, nil, 200},
				{"empty", "?limit=100", 100, 0, 0, nil, 200}, {"past end", "?offset=5", 20, 5, 2, nil, 200},
				{"not found", "", 20, 0, 0, missing, 404}, {"failure", "", 20, 0, 0, errors.New("storage"), 500},
			} {
				t.Run(tc.name, func(t *testing.T) {
					svc := mock.NewMockService(gomock.NewController(t))
					params := pagination.Params{Limit: tc.limit, Offset: tc.offset}
					item := ""
					if name == "warehouse" {
						page := pagination.Result[stock.WarehouseStockItem]{Total: tc.total}
						if int64(tc.offset) < tc.total {
							page.Data = []stock.WarehouseStockItem{{ProductID: productID, ProductName: "Coffee", VariantID: m.VariantID, VariantName: "Large", SKU: "L", Quantity: 7}}
							item = fmt.Sprintf(`{"product_id":%q,"product_name":"Coffee","variant_id":%q,"variant_name":"Large","sku":"L","quantity":7}`, productID, m.VariantID)
						}
						svc.EXPECT().ListWarehouseStocks(gomock.Any(), "org", m.WarehouseID, params).Return(page, tc.err)
					} else {
						page := pagination.Result[stock.VariantStockItem]{Total: tc.total}
						if int64(tc.offset) < tc.total {
							page.Data = []stock.VariantStockItem{{WarehouseID: m.WarehouseID, WarehouseName: "Main", Quantity: 0}}
							item = fmt.Sprintf(`{"warehouse_id":%q,"warehouse_name":"Main","quantity":0}`, m.WarehouseID)
						}
						svc.EXPECT().ListVariantStocks(gomock.Any(), "org", productID, m.VariantID, params).Return(page, tc.err)
					}
					w := get(svc, "org", path+tc.query)
					require.Equal(t, tc.status, w.Code)
					if tc.err == nil {
						require.JSONEq(t, fmt.Sprintf(`{"data":[%s],"pagination":{"limit":%d,"offset":%d,"total":%d}}`, item, tc.limit, tc.offset, tc.total), w.Body.String())
					} else if tc.status == 404 {
						require.Contains(t, w.Body.String(), "NOT_FOUND")
					} else {
						require.Contains(t, w.Body.String(), "INTERNAL_SERVER_ERROR")
					}
				})
			}
		})
	}
}

func TestMovementHistoryHandler(t *testing.T) {
	m := movement()
	m.ID = "019d0000-0000-7000-8000-000000000003"
	m.CreatedAt = time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC)
	get := func(svc stock.Service, org, path string) *httptest.ResponseRecorder {
		h := stock.NewHandler(svc)
		r := chi.NewRouter()
		r.Get("/stock-movements", h.ListMovements)
		r.Get("/stock-movements/{id}", h.GetMovement)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, testutil.WithCatalogueContext(httptest.NewRequest("GET", "/stock-movements"+path, nil), org, "user"))
		return w
	}
	item := `{"id":%q,"warehouse_id":%q,"variant_id":%q,"type":%q,"quantity":7,"reason":%s,"created_by":"user","created_at":"2026-12-20T01:00:00Z"}`
	defaults := pagination.Params{Limit: 20}
	for _, tc := range []struct {
		query  string
		filter stock.MovementFilter
		params pagination.Params
	}{
		{"", stock.MovementFilter{}, defaults},
		{"?warehouse_id=" + m.WarehouseID, stock.MovementFilter{WarehouseID: m.WarehouseID}, defaults},
		{"?variant_id=" + m.VariantID, stock.MovementFilter{VariantID: m.VariantID}, defaults},
		{"?type=purchase", stock.MovementFilter{Type: "purchase"}, defaults}, {"?type=sale", stock.MovementFilter{Type: "sale"}, defaults},
		{"?type=adjustment_increase", stock.MovementFilter{Type: "adjustment_increase"}, defaults}, {"?type=adjustment_decrease", stock.MovementFilter{Type: "adjustment_decrease"}, defaults},
		{"?warehouse_id=" + m.WarehouseID + "&variant_id=" + m.VariantID + "&type=sale&limit=1&offset=3", stock.MovementFilter{WarehouseID: m.WarehouseID, VariantID: m.VariantID, Type: "sale"}, pagination.Params{Limit: 1, Offset: 3}},
	} {
		t.Run("list"+tc.query, func(t *testing.T) {
			svc := mock.NewMockService(gomock.NewController(t))
			out := m
			if tc.filter.Type != "" {
				out.Type = tc.filter.Type
			}
			reasonJSON := "null"
			if strings.HasPrefix(string(out.Type), "adjustment") {
				reason := "count"
				out.Reason = &reason
				reasonJSON = `"count"`
			}
			total := tc.params.Offset + 1
			svc.EXPECT().ListMovements(gomock.Any(), "org", tc.filter, tc.params).Return(pagination.Result[domain.StockMovement]{Data: []domain.StockMovement{out}, Total: int64(total)}, nil)
			w := get(svc, "org", tc.query)
			require.Equal(t, 200, w.Code)
			require.JSONEq(t, fmt.Sprintf(`{"data":[%s],"pagination":{"limit":%d,"offset":%d,"total":%d}}`, fmt.Sprintf(item, m.ID, m.WarehouseID, m.VariantID, out.Type, reasonJSON), tc.params.Limit, tc.params.Offset, total), w.Body.String())
		})
	}
	for _, query := range []string{"warehouse_id=bad", "variant_id=bad", "type=other", "limit=0", "limit=101", "offset=-1", "limit=x", "offset=x", "search=count"} {
		t.Run(query, func(t *testing.T) {
			w := get(mock.NewMockService(gomock.NewController(t)), "org", "?"+query)
			require.Equal(t, 400, w.Code)
			require.Contains(t, w.Body.String(), "BAD_REQUEST")
		})
	}
	for _, path := range []string{"", "/" + m.ID} {
		t.Run("missing organization"+path, func(t *testing.T) {
			require.Equal(t, 400, get(mock.NewMockService(gomock.NewController(t)), "", path).Code)
		})
	}
	t.Run("empty", func(t *testing.T) {
		svc := mock.NewMockService(gomock.NewController(t))
		svc.EXPECT().ListMovements(gomock.Any(), "org", stock.MovementFilter{}, defaults).Return(pagination.Result[domain.StockMovement]{Data: []domain.StockMovement{}}, nil)
		w := get(svc, "org", "")
		require.Equal(t, 200, w.Code)
		require.JSONEq(t, `{"data":[],"pagination":{"limit":20,"offset":0,"total":0}}`, w.Body.String())
	})
	t.Run("list failure", func(t *testing.T) {
		svc := mock.NewMockService(gomock.NewController(t))
		svc.EXPECT().ListMovements(gomock.Any(), "org", stock.MovementFilter{}, defaults).Return(pagination.Result[domain.StockMovement]{}, errors.New("storage"))
		require.Equal(t, 500, get(svc, "org", "").Code)
	})
	for _, tc := range []struct {
		name, id string
		err      error
		status   int
	}{{"detail", m.ID, nil, 200}, {"missing", m.ID, domain.ErrStockMovementNotFound, 404}, {"invalid", "bad", domain.ErrStockInvalidInput, 400}, {"failure", m.ID, errors.New("storage"), 500}} {
		t.Run(tc.name, func(t *testing.T) {
			svc := mock.NewMockService(gomock.NewController(t))
			svc.EXPECT().FindMovement(gomock.Any(), "org", tc.id).Return(m, tc.err)
			w := get(svc, "org", "/"+tc.id)
			require.Equal(t, tc.status, w.Code)
			if tc.err == nil {
				require.JSONEq(t, `{"data":`+fmt.Sprintf(item, m.ID, m.WarehouseID, m.VariantID, m.Type, "null")+`}`, w.Body.String())
			}
		})
	}
}

func TestHandlerCreateMovement(t *testing.T) {
	m := movement()
	body := fmt.Sprintf(`{"warehouse_id":%q,"variant_id":%q,"type":"purchase","quantity":7}`, m.WarehouseID, m.VariantID)
	for _, tc := range []struct {
		name   string
		kind   domain.StockMovementType
		err    error
		status int
	}{
		{"purchase", "purchase", nil, 201}, {"sale", "sale", nil, 201}, {"increase", "adjustment_increase", nil, 201}, {"decrease", "adjustment_decrease", nil, 201},
		{"warehouse missing", "purchase", domain.ErrWarehouseNotFound, 404}, {"variant missing", "sale", domain.ErrProductVariantNotFound, 404},
		{"invalid", "purchase", domain.ErrStockInvalidInput, 400}, {"insufficient", "sale", domain.ErrInsufficientStock, 409}, {"capacity", "purchase", domain.ErrStockCapacityExceeded, 409}, {"unexpected", "purchase", errors.New("storage"), 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := mock.NewMockService(gomock.NewController(t))
			input := m
			input.Type = tc.kind
			payload := strings.Replace(body, "purchase", string(tc.kind), 1)
			if tc.kind == "purchase" || tc.kind == "adjustment_increase" {
				input.AcquisitionCost = new(int64(0))
				if tc.kind == "adjustment_increase" {
					*input.AcquisitionCost = 12
				}
				payload = strings.TrimSuffix(payload, "}") + fmt.Sprintf(`,"unit_cost":%d}`, *input.AcquisitionCost)
			}
			reason := "count"
			reasonJSON := "null"
			if strings.HasPrefix(string(tc.kind), "adjustment") {
				input.Reason = &reason
				payload = strings.TrimSuffix(payload, "}") + `,"reason":"count"}`
				reasonJSON = `"count"`
			}
			out := input
			out.ID = "movement"
			out.CreatedAt = time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC)
			svc.EXPECT().CreateMovement(gomock.Any(), input).Return(out, tc.err)
			req := httptest.NewRequest("POST", "/stock-movements", strings.NewReader(payload))
			w := httptest.NewRecorder()
			stock.NewHandler(svc).CreateMovement(w, testutil.WithCatalogueContext(req, "org", "user"))
			require.Equal(t, tc.status, w.Code)
			if tc.err == nil {
				require.JSONEq(t, fmt.Sprintf(`{"data":{"id":"movement","warehouse_id":%q,"variant_id":%q,"type":%q,"quantity":7,"reason":%s,"created_by":"user","created_at":"2026-12-20T01:00:00Z"}}`, m.WarehouseID, m.VariantID, tc.kind, reasonJSON), w.Body.String())
			}
		})
	}
	for name, payload := range map[string]string{
		"missing cost":    body,
		"negative cost":   strings.TrimSuffix(body, "}") + `,"unit_cost":-1}`,
		"overflow cost":   strings.TrimSuffix(body, "}") + `,"unit_cost":9223372036854775808}`,
		"fractional cost": strings.TrimSuffix(body, "}") + `,"unit_cost":1.5}`,
		"sale cost":       strings.Replace(body, `"purchase"`, `"sale","unit_cost":0`, 1),
		"loss cost":       strings.Replace(body, `"purchase"`, `"adjustment_decrease","reason":"count","unit_cost":1`, 1),
		"malformed":       "{", "missing organization": body, "missing user": body,
		"missing warehouse": strings.Replace(body, m.WarehouseID, "", 1), "missing variant": strings.Replace(body, m.VariantID, "", 1),
		"bad warehouse": strings.Replace(body, m.WarehouseID, "bad", 1), "bad variant": strings.Replace(body, m.VariantID, "bad", 1),
		"unknown type": strings.Replace(body, "purchase", "other", 1), "missing reason": strings.Replace(body, "purchase", "adjustment_increase", 1),
		"blank reason": strings.Replace(body, `"purchase"`, `"adjustment_decrease","reason":"  "`, 1),
		"zero":         strings.Replace(body, ":7}", ":0}", 1), "negative": strings.Replace(body, ":7}", ":-1}", 1), "overflow": strings.Replace(body, ":7}", ":2147483648}", 1),
	} {
		t.Run(name, func(t *testing.T) {
			org, user, status := "org", "user", 400
			if name == "missing organization" {
				org = ""
			}
			if name == "missing user" {
				user = ""
				status = 401
			}
			req := httptest.NewRequest("POST", "/stock-movements", strings.NewReader(payload))
			w := httptest.NewRecorder()
			stock.NewHandler(mock.NewMockService(gomock.NewController(t))).CreateMovement(w, testutil.WithCatalogueContext(req, org, user))
			require.Equal(t, status, w.Code)
		})
	}
}
