package product_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/product"
	"bearuang/internal/module/catalogue/product/mock"
	"bearuang/internal/pagination"
	"bearuang/internal/principal"
	"bearuang/tests/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Create(t *testing.T) {
	failure := errors.New("storage failed")
	variantDescription := "Hot coffee with a rich aroma"
	createdDefault := domain.Product{
		ID:             "prod-1",
		OrganizationID: "org-1",
		Name:           "Iced Latte",
		Description:    "A smooth coffee drink",
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      "user-1",
		Variants: []domain.ProductVariant{
			{ID: "var-1", ProductID: "prod-1", Name: "Iced Latte", Price: 0, Currency: "IDR", Stock: 0, SKU: "iced-latte", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"},
		},
	}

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
			name:   "creates product without variants",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Iced Latte","description":"A smooth coffee drink"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Iced Latte", Description: "A smooth coffee drink"}, nil).Return(createdDefault, nil)
			},
			wantStatus: http.StatusCreated,
		},
		{
			name:   "creates product with explicit variants",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Coffee","description":"Freshly brewed coffee","status":"active","variants":[{"name":"Hot","description":"Hot coffee with a rich aroma","price":12000,"sku":"coffee-hot"}]}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Coffee", Description: "Freshly brewed coffee", Status: domain.CatalogueStatusActive}, []domain.ProductVariant{
					{Name: "Hot", Description: &variantDescription, Price: 12000, SKU: "coffee-hot"},
				}).Return(createdDefault, nil)
			},
			wantStatus: http.StatusCreated,
		},
		{
			name:       "missing organization context",
			userID:     "user-1",
			body:       `{"name":"Iced Latte"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing principal context",
			orgID:      "org-1",
			body:       `{"name":"Iced Latte"}`,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "INVALID_CREDENTIALS",
		},
		{
			name:       "unknown field",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Coffee","description":"Coffee description","unexpected":true}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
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
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing description",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Coffee"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid status",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Coffee","description":"Coffee description","status":"archived"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "variant negative price",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Coffee","description":"Coffee description","variants":[{"name":"Hot","price":-1,"sku":"coffee-hot"}]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name: "rejects nested initial stock", orgID: "org-1", userID: "user-1", body: `{"name":"Coffee","description":"Coffee description","variants":[{"name":"Hot","price":100,"stock":5,"sku":"coffee-hot"}]}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST",
		}, {
			name:       "variant negative stock",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Coffee","description":"Coffee description","variants":[{"name":"Hot","price":100,"stock":-5,"sku":"coffee-hot"}]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:   "sku conflict",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Iced Latte","description":"A smooth coffee drink"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Iced Latte", Description: "A smooth coffee drink"}, nil).Return(createdDefault, domain.ErrProductVariantSKUConflict)
			},
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
		{
			name:   "service failure",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Iced Latte","description":"A smooth coffee drink"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), domain.Product{OrganizationID: "org-1", CreatedBy: "user-1", Name: "Iced Latte", Description: "A smooth coffee drink"}, nil).Return(createdDefault, failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/products", strings.NewReader(tc.body))
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
			if tc.wantStatus == http.StatusCreated {
				assert.JSONEq(t, `{"data":{"id":"prod-1","organization_id":"org-1","name":"Iced Latte","description":"A smooth coffee drink","status":"active","created_by":"user-1","variants":[{"id":"var-1","product_id":"prod-1","name":"Iced Latte","description":null,"price":0,"currency":"IDR","stock":0,"sku":"iced-latte","status":"active","created_by":"user-1"}]}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_CreateWithNonUserPrincipal(t *testing.T) {
	// Given
	mockService := mock.NewMockService(gomock.NewController(t))
	mockService.EXPECT().Create(gomock.Any(), domain.Product{OrganizationID: "org-1", CreatedBy: "api-key-1", Name: "Coffee", Description: "Coffee description"}, nil).Return(domain.Product{
		ID:             "prod-1",
		OrganizationID: "org-1",
		Name:           "Coffee",
		Description:    "Coffee description",
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      "api-key-1",
	}, nil)

	req := httptest.NewRequest(http.MethodPost, "/products", strings.NewReader(`{"name":"Coffee","description":"Coffee description"}`))
	req = testutil.WithCatalogueContext(req, "org-1", "")
	ctx := principal.WithContext(req.Context(), domain.Principal{
		ID:   "api-key-1",
		Kind: domain.PrincipalKind("api_key"),
	})
	req = req.WithContext(ctx)

	response := httptest.NewRecorder()

	// When
	testutil.NewProductRouter(mockService).ServeHTTP(response, req)

	// Then
	require.Equal(t, http.StatusCreated, response.Code)
}

func TestHandler_ListPagination(t *testing.T) {

	tests := []struct {
		query    string
		params   pagination.Params
		total    int64
		data     []domain.Product
		wantData string
	}{
		{"limit=1", pagination.Params{Limit: 1}, 3, []domain.Product{{ID: "p1", Name: "Tea"}}, `[{"id":"p1","organization_id":"","name":"Tea","description":"","status":"","created_by":""}]`},
		{"offset=20", pagination.Params{Limit: 20, Offset: 20}, 12, nil, `[]`},
		{"limit=100&offset=0", pagination.Params{Limit: 100}, 0, []domain.Product{}, `[]`},
		{"limit=2&offset=2", pagination.Params{Limit: 2, Offset: 2}, 3, []domain.Product{{ID: "p3", Name: "Tea"}}, `[{"id":"p3","organization_id":"","name":"Tea","description":"","status":"","created_by":""}]`},
		{"search=tea", pagination.Params{Limit: 20, Search: "tea"}, 1, []domain.Product{{ID: "p1", Name: "Tea"}}, `[{"id":"p1","organization_id":"","name":"Tea","description":"","status":"","created_by":""}]`},
	}

	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			mockService.EXPECT().List(gomock.Any(), "org-1", product.ListParams{Params: tc.params}).Return(pagination.Result[domain.Product]{Data: tc.data, Total: tc.total}, nil)
			req := httptest.NewRequest(http.MethodGet, "/products?"+tc.query, nil)
			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))

			// Then
			require.Equal(t, http.StatusOK, response.Code)
			want := fmt.Sprintf(`{"data":%s,"pagination":{"limit":%d,"offset":%d,"total":%d}}`, tc.wantData, tc.params.Limit, tc.params.Offset, tc.total)
			assert.JSONEq(t, want, response.Body.String())
		})
	}
	for _, query := range []string{"limit=0", "limit=101", "limit=abc", "offset=-1", "offset=", "offset=1.5", "category_id=invalid"} {
		t.Run(query, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products?"+query, nil)
			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))

			// Then
			require.Equal(t, http.StatusBadRequest, response.Code)
			assert.Contains(t, response.Body.String(), `"code":"BAD_REQUEST"`)
		})
	}
}

func TestHandler_ListCategory(t *testing.T) {
	const id = "01912345-1234-7123-8123-123456789abc"
	for _, search := range []string{"", "laptop"} {
		t.Run("category_id="+id+"&search="+search, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			params := product.ListParams{Params: pagination.Params{Limit: 20, Search: search}, CategoryID: id}
			mockService.EXPECT().List(gomock.Any(), "org-1", params).Return(pagination.Result[domain.Product]{}, nil)
			req := httptest.NewRequest(http.MethodGet, "/products?category_id="+id+"&search="+search, nil)
			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, testutil.WithCatalogueContext(req, "org-1", "user-1"))

			// Then
			require.Equal(t, http.StatusOK, response.Code)
		})
	}
}

func TestHandler_List(t *testing.T) {
	failure := errors.New("storage failed")
	products := []domain.Product{{ID: "prod-1", OrganizationID: "org-1", Name: "Iced Latte", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"}}

	tests := []struct {
		name       string
		orgID      string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantCode   string
	}{
		{
			name:  "lists products",
			orgID: "org-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().List(gomock.Any(), "org-1", product.ListParams{Params: pagination.Params{Limit: 20}}).Return(pagination.Result[domain.Product]{Data: products, Total: 1}, nil)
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
				mockService.EXPECT().List(gomock.Any(), "org-1", product.ListParams{Params: pagination.Params{Limit: 20}}).Return(pagination.Result[domain.Product]{Data: products, Total: 1}, failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, "user-1")
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
			if tc.wantStatus == http.StatusOK {
				assert.JSONEq(t, `{"data":[{"id":"prod-1","organization_id":"org-1","name":"Iced Latte","description":"","status":"active","created_by":"user-1"}],"pagination":{"limit":20,"offset":0,"total":1}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_Get(t *testing.T) {
	failure := errors.New("storage failed")
	p := domain.Product{
		ID:             "prod-1",
		OrganizationID: "org-1",
		Name:           "Iced Latte",
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      "user-1",
		Variants:       []domain.ProductVariant{{ID: "var-1", ProductID: "prod-1", Name: "Iced Latte", Price: 0, Currency: "IDR", Stock: 0, SKU: "iced-latte", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"}},
	}

	tests := []struct {
		name       string
		orgID      string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantCode   string
	}{
		{
			name:  "gets product",
			orgID: "org-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Find(gomock.Any(), "org-1", "prod-1").Return(p, nil)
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
				mockService.EXPECT().Find(gomock.Any(), "org-1", "prod-1").Return(p, domain.ErrProductNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:  "service failure",
			orgID: "org-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Find(gomock.Any(), "org-1", "prod-1").Return(p, failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, "user-1")
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, req)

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
	updated := domain.Product{ID: "prod-1", OrganizationID: "org-1", Name: "Latte", Description: "Rich milk coffee", Status: domain.CatalogueStatusInactive, CreatedBy: "user-1"}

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
			name:   "updates product",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Latte","description":"Rich milk coffee","status":"inactive"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), domain.Product{
					ID:             "prod-1",
					OrganizationID: "org-1",
					Name:           "Latte",
					Description:    "Rich milk coffee",
					Status:         domain.CatalogueStatusInactive,
				}, "user-1").Return(updated, nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "missing organization context",
			userID:     "user-1",
			body:       `{"name":"Latte","description":"Rich milk coffee","status":"inactive"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing principal context",
			orgID:      "org-1",
			body:       `{"name":"Latte","description":"Rich milk coffee","status":"inactive"}`,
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
			name:       "invalid status",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Latte","description":"Rich milk coffee","status":"archived"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing status",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Latte","description":"Rich milk coffee"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing description",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Latte","status":"inactive"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:   "not found",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Latte","description":"Rich milk coffee","status":"inactive"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), domain.Product{
					ID:             "prod-1",
					OrganizationID: "org-1",
					Name:           "Latte",
					Description:    "Rich milk coffee",
					Status:         domain.CatalogueStatusInactive,
				}, "user-1").Return(updated, domain.ErrProductNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:   "service failure",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Latte","description":"Rich milk coffee","status":"inactive"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), domain.Product{
					ID:             "prod-1",
					OrganizationID: "org-1",
					Name:           "Latte",
					Description:    "Rich milk coffee",
					Status:         domain.CatalogueStatusInactive,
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
			req := httptest.NewRequest(http.MethodPatch, "/products/prod-1", strings.NewReader(tc.body))
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
		})
	}
}

func TestHandlerStockConflict(t *testing.T) {
	for _, suffix := range []string{"", "/permanent"} {
		svc := mock.NewMockService(gomock.NewController(t))
		if suffix == "" {
			svc.EXPECT().SoftDelete(gomock.Any(), "org", "product", "actor").Return(domain.ErrStockConflict)
		} else {
			svc.EXPECT().PermanentDelete(gomock.Any(), "org", "product", "actor").Return(domain.ErrStockConflict)
		}
		req := httptest.NewRequest(http.MethodDelete, "/products/product"+suffix, nil)
		w := httptest.NewRecorder()
		testutil.NewProductRouter(svc).ServeHTTP(w, testutil.WithCatalogueContext(req, "org", "actor"))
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
			name:   "soft deletes product",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", "user-1").Return(nil)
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
				mockService.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", "user-1").Return(domain.ErrProductNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:   "service failure",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", "user-1").Return(failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, req)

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
			name:   "permanently deletes soft-deleted product",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "user-1").Return(nil)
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
				mockService.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "user-1").Return(domain.ErrProductNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:   "not soft deleted",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "user-1").Return(domain.ErrProductNotSoftDeleted)
			},
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
		{
			name:   "service failure",
			orgID:  "org-1",
			userID: "user-1",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "user-1").Return(failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1/permanent", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			response := httptest.NewRecorder()

			// When
			testutil.NewProductRouter(mockService).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
		})
	}
}
