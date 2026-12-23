package variant_test

import (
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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Create(t *testing.T) {
	failure := errors.New("storage failed")
	description := "A smooth dark roast"
	created := domain.ProductVariant{
		OrganizationID: "org-1", ProductID: "prod-1", CreatedBy: "user-1",
		Name: "Large", Description: &description, Price: 15000, Currency: "IDR", SKU: "coffee-large", Status: domain.CatalogueStatusActive,
	}
	expected := created
	expected.Currency, expected.Status = "", ""
	created.ID = "var-1"

	tests := []struct {
		name       string
		orgID      string
		userID     string
		body       string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantCode   string
	}{
		{
			name: "rejects initial stock", orgID: "org-1", userID: "user-1", body: `{"name":"Large","stock":10,"sku":"coffee-large"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST",
		}, {
			name: "creates variant", orgID: "org-1", userID: "user-1", body: `{"name":"Large","description":"A smooth dark roast","price":15000,"sku":"coffee-large"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), expected).Return(created, nil)
			},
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
			body:       `{"price":15000,"sku":"coffee-large"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing sku",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":15000}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "negative price",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":-100,"sku":"coffee-large"}`,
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
			body:       `{"name":"Large","price":100,"sku":"coffee-large","status":"archived"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name: "product not found", orgID: "org-1", userID: "user-1", body: `{"name":"Large","description":"A smooth dark roast","price":15000,"sku":"coffee-large"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), expected).Return(created, domain.ErrProductNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name: "sku conflict", orgID: "org-1", userID: "user-1", body: `{"name":"Large","description":"A smooth dark roast","price":15000,"sku":"coffee-large"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), expected).Return(created, domain.ErrProductVariantSKUConflict)
			},
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
		{
			name: "service failure", orgID: "org-1", userID: "user-1", body: `{"name":"Large","description":"A smooth dark roast","price":15000,"sku":"coffee-large"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), expected).Return(created, failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/products/prod-1/variants", strings.NewReader(tc.body))
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewVariantRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
			if tc.wantStatus == http.StatusCreated {
				assert.JSONEq(t, `{"data":{"id":"var-1","product_id":"prod-1","name":"Large","description":"A smooth dark roast","price":15000,"currency":"IDR","stock":0,"sku":"coffee-large","status":"active","created_by":"user-1"}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_CreateWithNonUserPrincipal(t *testing.T) {
	// Given
	mockService := mock.NewMockService(gomock.NewController(t))
	created := domain.ProductVariant{
		OrganizationID: "org-1", ProductID: "prod-1", CreatedBy: "api-key-1",
		Name: "Large", Price: 15000, Currency: "IDR", SKU: "coffee-large", Status: domain.CatalogueStatusActive,
	}
	expected := created
	expected.Currency, expected.Status = "", ""
	created.ID = "var-1"
	mockService.EXPECT().Create(gomock.Any(), expected).Return(created, nil)

	req := httptest.NewRequest(http.MethodPost, "/products/prod-1/variants", strings.NewReader(`{"name":"Large","price":15000,"sku":"coffee-large"}`))
	req = testutil.WithCatalogueContext(req, "org-1", "")
	ctx := principal.WithContext(req.Context(), domain.Principal{
		ID:   "api-key-1",
		Kind: domain.PrincipalKind("api_key"),
	})
	req = req.WithContext(ctx)

	response := httptest.NewRecorder()

	// When
	testutil.NewVariantRouter(mockService).ServeHTTP(response, req)

	// Then
	require.Equal(t, http.StatusCreated, response.Code)
}

func TestHandler_ListPagination(t *testing.T) {
	item := []domain.ProductVariant{{ID: "v1", ProductID: "prod-1", Name: "Large"}}
	const data = `[{"id":"v1","product_id":"prod-1","name":"Large","description":null,"price":0,"currency":"","stock":0,"sku":"","status":"","created_by":""}]`

	tests := []struct {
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
	}

	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			mockService.EXPECT().ListByProductPaginated(gomock.Any(), "org-1", "prod-1", tc.params).Return(pagination.Result[domain.ProductVariant]{Data: tc.data, Total: tc.total}, nil)
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1/variants?"+tc.query, nil)
			response := httptest.NewRecorder()

			// When
			testutil.NewVariantRouter(mockService).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))

			// Then
			require.Equal(t, http.StatusOK, response.Code)
			want := fmt.Sprintf(`{"data":%s,"pagination":{"limit":%d,"offset":%d,"total":%d}}`, tc.wantData, tc.params.Limit, tc.params.Offset, tc.total)
			assert.JSONEq(t, want, response.Body.String())
		})
	}
	for _, query := range []string{"limit=0", "limit=101", "limit=abc", "offset=-1", "offset=", "offset=1.5"} {
		t.Run(query, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1/variants?"+query, nil)
			response := httptest.NewRecorder()

			// When
			testutil.NewVariantRouter(mockService).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))

			// Then
			require.Equal(t, http.StatusBadRequest, response.Code)
			assert.Contains(t, response.Body.String(), `"code":"BAD_REQUEST"`)
		})
	}
}

func TestHandler_List(t *testing.T) {
	failure := errors.New("storage failed")
	variants := []domain.ProductVariant{
		{ID: "var-1", ProductID: "prod-1", Name: "Regular", Price: 0, Currency: "IDR", Stock: 0, SKU: "regular", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"},
	}

	tests := []struct {
		name       string
		orgID      string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantCode   string
	}{
		{
			name:  "lists variants",
			orgID: "org-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().ListByProductPaginated(gomock.Any(), "org-1", "prod-1", pagination.Params{Limit: 20}).Return(pagination.Result[domain.ProductVariant]{Data: variants, Total: 1}, nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "missing organization context",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:  "service failure",
			orgID: "org-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().ListByProductPaginated(gomock.Any(), "org-1", "prod-1", pagination.Params{Limit: 20}).Return(pagination.Result[domain.ProductVariant]{Data: variants, Total: 1}, failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1/variants", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, "user-1")
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewVariantRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
			if tc.wantStatus == http.StatusOK {
				assert.JSONEq(t, `{"data":[{"id":"var-1","product_id":"prod-1","name":"Regular","description":null,"price":0,"currency":"IDR","stock":0,"sku":"regular","status":"active","created_by":"user-1"}],"pagination":{"limit":20,"offset":0,"total":1}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_Get(t *testing.T) {
	failure := errors.New("storage failed")
	v := domain.ProductVariant{ID: "var-1", ProductID: "prod-1", Name: "Regular", Price: 10000, Currency: "IDR", Stock: 5, SKU: "regular", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"}

	tests := []struct {
		name       string
		orgID      string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantCode   string
	}{
		{
			name:  "gets variant",
			orgID: "org-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Find(gomock.Any(), "org-1", "prod-1", "var-1").Return(v, nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "missing organization context",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:  "not found",
			orgID: "org-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Find(gomock.Any(), "org-1", "prod-1", "var-1").Return(v, domain.ErrProductVariantNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:  "service failure",
			orgID: "org-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Find(gomock.Any(), "org-1", "prod-1", "var-1").Return(v, failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1/variants/var-1", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, "user-1")
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewVariantRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
		})
	}
}

func TestHandler_Update(t *testing.T) {
	failure := errors.New("storage failed")
	updated := domain.ProductVariant{ID: "var-1", OrganizationID: "org-1", ProductID: "prod-1", Name: "Large", Price: 20000, Currency: "IDR", Stock: 5, SKU: "large", Status: domain.CatalogueStatusInactive, CreatedBy: "user-1"}

	tests := []struct {
		name       string
		orgID      string
		userID     string
		body       string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantCode   string
	}{
		{
			name: "rejects stock overwrite", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":0,"sku":"large","status":"inactive"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST",
		}, {
			name: "updates variant", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"sku":"large","status":"inactive"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), domain.ProductVariant{
					ID:             "var-1",
					OrganizationID: "org-1",
					ProductID:      "prod-1",
					Name:           "Large",
					Price:          20000,
					SKU:            "large", Status: domain.CatalogueStatusInactive,
				}, "user-1").Return(updated, nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "missing organization context",
			userID:     "user-1",
			body:       `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing principal context",
			orgID:      "org-1",
			body:       `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`,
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
			name:       "negative price",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":-1,"sku":"large","status":"inactive"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing fields",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Changed"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid status",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":20000,"sku":"large","status":"archived"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing status",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Large","price":20000,"sku":"large"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name: "not found", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"sku":"large","status":"inactive"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), domain.ProductVariant{
					ID:             "var-1",
					OrganizationID: "org-1",
					ProductID:      "prod-1",
					Name:           "Large",
					Price:          20000,
					SKU:            "large", Status: domain.CatalogueStatusInactive,
				}, "user-1").Return(updated, domain.ErrProductVariantNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name: "sku conflict", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"sku":"large","status":"inactive"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), domain.ProductVariant{
					ID:             "var-1",
					OrganizationID: "org-1",
					ProductID:      "prod-1",
					Name:           "Large",
					Price:          20000,
					SKU:            "large", Status: domain.CatalogueStatusInactive,
				}, "user-1").Return(updated, domain.ErrProductVariantSKUConflict)
			},
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
		{
			name: "service failure", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"sku":"large","status":"inactive"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), domain.ProductVariant{
					ID:             "var-1",
					OrganizationID: "org-1",
					ProductID:      "prod-1",
					Name:           "Large",
					Price:          20000,
					SKU:            "large", Status: domain.CatalogueStatusInactive,
				}, "user-1").Return(updated, failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPatch, "/products/prod-1/variants/var-1", strings.NewReader(tc.body))
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewVariantRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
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
	// Given
	mockService := mock.NewMockService(gomock.NewController(t))
	mockService.EXPECT().Update(gomock.Any(), domain.ProductVariant{
		ID: "var-1", OrganizationID: "org-1", ProductID: "prod-1", Name: "Large",
		Description: &description, Price: 20000, SKU: "large", Status: domain.CatalogueStatusInactive,
	}, "user-1").Return(updated, nil)

	req := httptest.NewRequest(http.MethodPatch, "/products/prod-1/variants/var-1", strings.NewReader(`{"name":"Large","description":"Updated description","price":20000,"sku":"large","status":"inactive"}`))
	response := httptest.NewRecorder()

	// When
	testutil.NewVariantRouter(mockService).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))

	// Then
	require.Equal(t, http.StatusOK, response.Code)
	assert.JSONEq(t, `{"data":{"id":"var-1","product_id":"prod-1","name":"Large","description":"Updated description","price":20000,"currency":"IDR","stock":5,"sku":"large","status":"inactive","created_by":"user-1"}}`, response.Body.String())
}

func TestHandlerStockConflict(t *testing.T) {
	for _, suffix := range []string{"", "/permanent"} {
		svc := mock.NewMockService(gomock.NewController(t))
		if suffix == "" {
			svc.EXPECT().SoftDelete(gomock.Any(), "org", "product", "variant", "actor").Return(domain.ErrStockConflict)
		} else {
			svc.EXPECT().PermanentDelete(gomock.Any(), "org", "product", "variant", "actor").Return(domain.ErrStockConflict)
		}
		req := httptest.NewRequest(http.MethodDelete, "/products/product/variants/variant"+suffix, nil)
		w := httptest.NewRecorder()
		testutil.NewVariantRouter(svc).ServeHTTP(w, testutil.WithCatalogueContext(req, "org", "actor"))
		assert.Equal(t, http.StatusConflict, w.Code)
	}
}

func TestHandler_Delete(t *testing.T) {
	failure := errors.New("storage failed")

	tests := []struct {
		name       string
		orgID      string
		userID     string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantCode   string
	}{
		{
			name:   "soft deletes variant",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", "var-1", "user-1").Return(nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "missing organization context",
			userID:     "user-1",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing principal context",
			orgID:      "org-1",
			wantStatus: http.StatusUnauthorized,
			wantCode:   "INVALID_CREDENTIALS",
		},
		{
			name:   "not found",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", "var-1", "user-1").Return(domain.ErrProductVariantNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:   "service failure",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", "var-1", "user-1").Return(failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1/variants/var-1", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewVariantRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
		})
	}
}

func TestHandler_PermanentDelete(t *testing.T) {
	failure := errors.New("storage failed")

	tests := []struct {
		name       string
		orgID      string
		userID     string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantCode   string
	}{
		{
			name:   "permanently deletes soft-deleted variant",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "var-1", "user-1").Return(nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "missing organization context",
			userID:     "user-1",
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing principal context",
			orgID:      "org-1",
			wantStatus: http.StatusUnauthorized,
			wantCode:   "INVALID_CREDENTIALS",
		},
		{
			name:   "not found",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "var-1", "user-1").Return(domain.ErrProductVariantNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:   "not soft deleted",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "var-1", "user-1").Return(domain.ErrProductVariantNotSoftDeleted)
			},
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
		{
			name:   "service failure",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "var-1", "user-1").Return(failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1/variants/var-1/permanent", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewVariantRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
		})
	}
}
