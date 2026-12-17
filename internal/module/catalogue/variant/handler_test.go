package variant_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/variant/mock"
	"bearuang/internal/pagination"
	"bearuang/internal/principal"
	"bearuang/tests/testutil"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Create(t *testing.T) {
	failure := errors.New("storage failed")
	description := "A smooth dark roast"
	created := domain.ProductVariant{
		OrganizationID: "org-1", ProductID: "prod-1", CreatedBy: "user-1",
		Name: "Large", Description: &description, Price: 15000, Currency: "IDR", Stock: 10, SKU: "coffee-large", Status: domain.CatalogueStatusActive,
	}
	expected := created
	expected.Currency, expected.Status = "", ""
	created.ID = "var-1"

	for _, tt := range []struct {
		name       string
		orgID      string
		userID     string
		body       string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "creates variant",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","description":"A smooth dark roast","price":15000,"stock":10,"sku":"coffee-large"}`,
			call:       true,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "missing organization context",
			userID:     "user-1",
			body:       `{"name":"Large","price":15000,"stock":10,"sku":"coffee-large"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing principal context",
			orgID:      "org-1",
			body:       `{"name":"Large","price":15000,"stock":10,"sku":"coffee-large"}`,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "INVALID_CREDENTIALS",
		},
		{
			name:       "invalid json",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing name",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"price":15000,"stock":10,"sku":"coffee-large"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing sku",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":15000,"stock":10}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "negative price",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":-100,"stock":10,"sku":"coffee-large"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "negative stock",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":100,"stock":-1,"sku":"coffee-large"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid status",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":100,"stock":1,"sku":"coffee-large","status":"archived"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "product not found",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","description":"A smooth dark roast","price":15000,"stock":10,"sku":"coffee-large"}`,
			call:       true,
			err:        domain.ErrProductNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:       "sku conflict",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","description":"A smooth dark roast","price":15000,"stock":10,"sku":"coffee-large"}`,
			call:       true,
			err:        domain.ErrProductVariantSKUConflict,
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
		{
			name:       "service failure",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","description":"A smooth dark roast","price":15000,"stock":10,"sku":"coffee-large"}`,
			call:       true,
			err:        failure,
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/products/prod-1/variants", strings.NewReader(tt.body))
			req = testutil.WithCatalogueContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().Create(gomock.Any(), expected).Return(created, tt.err)
			}

			response := httptest.NewRecorder()
			testutil.NewVariantRouter(service).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
			if tt.wantStatus == http.StatusCreated {
				require.JSONEq(t, `{"data":{"id":"var-1","product_id":"prod-1","name":"Large","description":"A smooth dark roast","price":15000,"currency":"IDR","stock":10,"sku":"coffee-large","status":"active","created_by":"user-1"}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_CreateWithNonUserPrincipal(t *testing.T) {
	service := mock.NewMockService(gomock.NewController(t))
	created := domain.ProductVariant{
		OrganizationID: "org-1", ProductID: "prod-1", CreatedBy: "api-key-1",
		Name: "Large", Price: 15000, Currency: "IDR", Stock: 10, SKU: "coffee-large", Status: domain.CatalogueStatusActive,
	}
	expected := created
	expected.Currency, expected.Status = "", ""
	created.ID = "var-1"
	service.EXPECT().Create(gomock.Any(), expected).Return(created, nil)

	req := httptest.NewRequest(http.MethodPost, "/products/prod-1/variants", strings.NewReader(`{"name":"Large","price":15000,"stock":10,"sku":"coffee-large"}`))
	req = testutil.WithCatalogueContext(req, "org-1", "")
	ctx := principal.WithContext(req.Context(), domain.Principal{
		ID:   "api-key-1",
		Kind: domain.PrincipalKind("api_key"),
	})
	req = req.WithContext(ctx)

	response := httptest.NewRecorder()
	testutil.NewVariantRouter(service).ServeHTTP(response, req)

	require.Equal(t, http.StatusCreated, response.Code)
}

func TestHandler_ListPagination(t *testing.T) {
	item := []domain.ProductVariant{{ID: "v1", ProductID: "prod-1", Name: "Large"}}
	const data = `[{"id":"v1","product_id":"prod-1","name":"Large","description":null,"price":0,"currency":"","stock":0,"sku":"","status":"","created_by":""}]`
	for _, tt := range []struct {
		query    string
		params   pagination.Params
		total    int64
		data     []domain.ProductVariant
		wantData string
	}{
		{"limit=1", pagination.Params{Limit: 1}, 3, item, data},
		{"offset=20", pagination.Params{Limit: 20, Offset: 20}, 12, nil, `[]`},
		{"limit=100&offset=0", pagination.Params{Limit: 100}, 0, []domain.ProductVariant{}, `[]`},
		{"limit=2&offset=2", pagination.Params{Limit: 2, Offset: 2}, 3, item, data},
		{"search=large", pagination.Params{Limit: 20, Search: "large"}, 1, item, data},
	} {
		t.Run(tt.query, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			service.EXPECT().ListByProductPaginated(gomock.Any(), "org-1", "prod-1", tt.params).Return(pagination.Result[domain.ProductVariant]{Data: tt.data, Total: tt.total}, nil)
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1/variants?"+tt.query, nil)
			response := httptest.NewRecorder()
			testutil.NewVariantRouter(service).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))
			require.Equal(t, http.StatusOK, response.Code)
			want := fmt.Sprintf(`{"data":%s,"pagination":{"limit":%d,"offset":%d,"total":%d}}`, tt.wantData, tt.params.Limit, tt.params.Offset, tt.total)
			require.JSONEq(t, want, response.Body.String())
		})
	}
	for _, query := range []string{"limit=0", "limit=101", "limit=abc", "offset=-1", "offset=", "offset=1.5"} {
		t.Run(query, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1/variants?"+query, nil)
			response := httptest.NewRecorder()
			testutil.NewVariantRouter(service).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))
			require.Equal(t, http.StatusBadRequest, response.Code)
			require.Contains(t, response.Body.String(), `"code":"BAD_REQUEST"`)
		})
	}
}

func TestHandler_List(t *testing.T) {
	failure := errors.New("storage failed")
	variants := []domain.ProductVariant{
		{ID: "var-1", ProductID: "prod-1", Name: "Regular", Price: 0, Currency: "IDR", Stock: 0, SKU: "regular", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"},
	}

	for _, tt := range []struct {
		name       string
		orgID      string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "lists variants", orgID: "org-1", call: true, wantStatus: http.StatusOK},
		{name: "missing organization context", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "service failure", orgID: "org-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1/variants", nil)
			req = testutil.WithCatalogueContext(req, tt.orgID, "user-1")
			if tt.call {
				service.EXPECT().ListByProductPaginated(gomock.Any(), "org-1", "prod-1", pagination.Params{Limit: 20}).Return(pagination.Result[domain.ProductVariant]{Data: variants, Total: 1}, tt.err)
			}

			response := httptest.NewRecorder()
			testutil.NewVariantRouter(service).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
			if tt.wantStatus == http.StatusOK {
				require.JSONEq(t, `{"data":[{"id":"var-1","product_id":"prod-1","name":"Regular","description":null,"price":0,"currency":"IDR","stock":0,"sku":"regular","status":"active","created_by":"user-1"}],"pagination":{"limit":20,"offset":0,"total":1}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_Get(t *testing.T) {
	failure := errors.New("storage failed")
	v := domain.ProductVariant{ID: "var-1", ProductID: "prod-1", Name: "Regular", Price: 10000, Currency: "IDR", Stock: 5, SKU: "regular", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"}

	for _, tt := range []struct {
		name       string
		orgID      string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "gets variant", orgID: "org-1", call: true, wantStatus: http.StatusOK},
		{name: "missing organization context", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "not found", orgID: "org-1", call: true, err: domain.ErrProductVariantNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "service failure", orgID: "org-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1/variants/var-1", nil)
			req = testutil.WithCatalogueContext(req, tt.orgID, "user-1")
			if tt.call {
				service.EXPECT().Find(gomock.Any(), "org-1", "prod-1", "var-1").Return(v, tt.err)
			}

			response := httptest.NewRecorder()
			testutil.NewVariantRouter(service).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
		})
	}
}

func TestHandler_Update(t *testing.T) {
	failure := errors.New("storage failed")
	updated := domain.ProductVariant{ID: "var-1", OrganizationID: "org-1", ProductID: "prod-1", Name: "Large", Price: 20000, Currency: "IDR", Stock: 5, SKU: "large", Status: domain.CatalogueStatusInactive, CreatedBy: "user-1"}

	for _, tt := range []struct {
		name       string
		orgID      string
		userID     string
		body       string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "updates variant", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, call: true, wantStatus: http.StatusOK},
		{name: "missing organization context", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing principal context", orgID: "org-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, wantStatus: http.StatusUnauthorized, wantCode: "INVALID_CREDENTIALS"},
		{name: "invalid json", orgID: "org-1", userID: "user-1", body: `{`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "negative price", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":-1,"stock":5,"sku":"large","status":"inactive"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing fields", orgID: "org-1", userID: "user-1", body: `{"name":"Changed"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "invalid status", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"archived"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing status", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "not found", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, call: true, err: domain.ErrProductVariantNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "sku conflict", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, call: true, err: domain.ErrProductVariantSKUConflict, wantStatus: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "service failure", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPatch, "/products/prod-1/variants/var-1", strings.NewReader(tt.body))
			req = testutil.WithCatalogueContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().Update(gomock.Any(), domain.ProductVariant{
					ID:             "var-1",
					OrganizationID: "org-1",
					ProductID:      "prod-1",
					Name:           "Large",
					Price:          20000,
					Stock:          5,
					SKU:            "large",
					Status:         domain.CatalogueStatusInactive,
				}, tt.userID).DoAndReturn(func(_ context.Context, _ domain.ProductVariant, _ string) (domain.ProductVariant, error) {
					return updated, tt.err
				})
			}

			response := httptest.NewRecorder()
			testutil.NewVariantRouter(service).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
		})
	}
}

func TestHandler_UpdateDescription(t *testing.T) {
	description := "Updated description"
	updated := domain.ProductVariant{
		ID: "var-1", OrganizationID: "org-1", ProductID: "prod-1", Name: "Large",
		Description: &description, Price: 20000, Currency: "IDR", Stock: 5, SKU: "large",
		Status: domain.CatalogueStatusInactive, CreatedBy: "user-1",
	}
	service := mock.NewMockService(gomock.NewController(t))
	service.EXPECT().Update(gomock.Any(), domain.ProductVariant{
		ID: "var-1", OrganizationID: "org-1", ProductID: "prod-1", Name: "Large",
		Description: &description, Price: 20000, Stock: 5, SKU: "large", Status: domain.CatalogueStatusInactive,
	}, "user-1").Return(updated, nil)

	req := httptest.NewRequest(http.MethodPatch, "/products/prod-1/variants/var-1", strings.NewReader(`{"name":"Large","description":"Updated description","price":20000,"stock":5,"sku":"large","status":"inactive"}`))
	response := httptest.NewRecorder()
	testutil.NewVariantRouter(service).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))

	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"data":{"id":"var-1","product_id":"prod-1","name":"Large","description":"Updated description","price":20000,"currency":"IDR","stock":5,"sku":"large","status":"inactive","created_by":"user-1"}}`, response.Body.String())
}

func TestHandler_Delete(t *testing.T) {
	failure := errors.New("storage failed")

	for _, tt := range []struct {
		name       string
		orgID      string
		userID     string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "soft deletes variant", orgID: "org-1", userID: "user-1", call: true, wantStatus: http.StatusNoContent},
		{name: "missing organization context", userID: "user-1", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing principal context", orgID: "org-1", wantStatus: http.StatusUnauthorized, wantCode: "INVALID_CREDENTIALS"},
		{name: "not found", orgID: "org-1", userID: "user-1", call: true, err: domain.ErrProductVariantNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "service failure", orgID: "org-1", userID: "user-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1/variants/var-1", nil)
			req = testutil.WithCatalogueContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", "var-1", tt.userID).Return(tt.err)
			}

			response := httptest.NewRecorder()
			testutil.NewVariantRouter(service).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
		})
	}
}

func TestHandler_PermanentDelete(t *testing.T) {
	failure := errors.New("storage failed")

	for _, tt := range []struct {
		name       string
		orgID      string
		userID     string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "permanently deletes soft-deleted variant", orgID: "org-1", userID: "user-1", call: true, wantStatus: http.StatusNoContent},
		{name: "missing organization context", userID: "user-1", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing principal context", orgID: "org-1", wantStatus: http.StatusUnauthorized, wantCode: "INVALID_CREDENTIALS"},
		{name: "not found", orgID: "org-1", userID: "user-1", call: true, err: domain.ErrProductVariantNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "not soft deleted", orgID: "org-1", userID: "user-1", call: true, err: domain.ErrProductVariantNotSoftDeleted, wantStatus: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "service failure", orgID: "org-1", userID: "user-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1/variants/var-1/permanent", nil)
			req = testutil.WithCatalogueContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "var-1", tt.userID).Return(tt.err)
			}

			response := httptest.NewRecorder()
			testutil.NewVariantRouter(service).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
		})
	}
}
