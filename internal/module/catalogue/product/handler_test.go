package product

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/product/mock"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/principal"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func withProductContext(req *http.Request, orgID, userID string) *http.Request {
	ctx := req.Context()
	if orgID != "" {
		ctx = organizationcontext.WithContext(ctx, orgID)
	}
	if userID != "" {
		ctx = principal.WithContext(ctx, domain.Principal{ID: userID, Kind: domain.PrincipalKindUser})
	}
	return req.WithContext(ctx)
}

func newProductRouter(h *handler) http.Handler {
	r := chi.NewRouter()
	r.Post("/products", h.Create)
	r.Get("/products", h.List)
	r.Get("/products/{id}", h.Get)
	r.Patch("/products/{id}", h.Update)
	r.Delete("/products/{id}", h.Delete)
	r.Delete("/products/{id}/permanent", h.PermanentDelete)
	return r
}

func TestHandler_Create(t *testing.T) {
	failure := errors.New("storage failed")
	createdDefault := domain.Product{
		ID:             "prod-1",
		OrganizationID: "org-1",
		Name:           "Iced Latte",
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      "user-1",
		Variants: []domain.ProductVariant{
			{ID: "var-1", ProductID: "prod-1", Name: "Iced Latte", Price: 0, Currency: "IDR", Stock: 0, SKU: "iced-latte", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"},
		},
	}

	for _, tt := range []struct {
		name             string
		orgID            string
		userID           string
		body             string
		call             bool
		expectedProduct  domain.Product
		expectedVariants []domain.ProductVariant
		err              error
		wantStatus       int
		wantCode         string
	}{
		{
			name:            "creates product without variants",
			orgID:           "org-1",
			userID:          "user-1",
			body:            `{"name":"Iced Latte"}`,
			call:            true,
			expectedProduct: domain.Product{OrganizationID: "org-1", Name: "Iced Latte", CreatedBy: "user-1"},
			wantStatus:      http.StatusCreated,
		},
		{
			name:            "creates product with explicit variants",
			orgID:           "org-1",
			userID:          "user-1",
			body:            `{"name":"Coffee","status":"active","variants":[{"name":"Hot","price":12000,"stock":5,"sku":"coffee-hot"}]}`,
			call:            true,
			expectedProduct: domain.Product{OrganizationID: "org-1", Name: "Coffee", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"},
			expectedVariants: []domain.ProductVariant{
				{Name: "Hot", Price: 12000, Stock: 5, SKU: "coffee-hot"},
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
			name:       "invalid status",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Coffee","status":"archived"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "variant negative price",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Coffee","variants":[{"name":"Hot","price":-1,"stock":5,"sku":"coffee-hot"}]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "variant negative stock",
			orgID:      "org-1",
			userID:     "user-1",
			body:       `{"name":"Coffee","variants":[{"name":"Hot","price":100,"stock":-5,"sku":"coffee-hot"}]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:            "sku conflict",
			orgID:           "org-1",
			userID:          "user-1",
			body:            `{"name":"Iced Latte"}`,
			call:            true,
			expectedProduct: domain.Product{OrganizationID: "org-1", Name: "Iced Latte", CreatedBy: "user-1"},
			err:             domain.ErrProductVariantSKUConflict,
			wantStatus:      http.StatusConflict,
			wantCode:        "CONFLICT",
		},
		{
			name:            "service failure",
			orgID:           "org-1",
			userID:          "user-1",
			body:            `{"name":"Iced Latte"}`,
			call:            true,
			expectedProduct: domain.Product{OrganizationID: "org-1", Name: "Iced Latte", CreatedBy: "user-1"},
			err:             failure,
			wantStatus:      http.StatusInternalServerError,
			wantCode:        "INTERNAL_SERVER_ERROR",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/products", strings.NewReader(tt.body))
			req = withProductContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().Create(gomock.Any(), tt.expectedProduct, tt.expectedVariants).Return(createdDefault, tt.err)
			}

			response := httptest.NewRecorder()
			newProductRouter(NewHandler(service)).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
			if tt.wantStatus == http.StatusCreated {
				require.JSONEq(t, `{"data":{"id":"prod-1","organization_id":"org-1","name":"Iced Latte","status":"active","created_by":"user-1","variants":[{"id":"var-1","product_id":"prod-1","name":"Iced Latte","price":0,"currency":"IDR","stock":0,"sku":"iced-latte","status":"active","created_by":"user-1"}]}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_CreateWithNonUserPrincipal(t *testing.T) {
	service := mock.NewMockService(gomock.NewController(t))
	service.EXPECT().Create(gomock.Any(), domain.Product{
		OrganizationID: "org-1",
		Name:           "Coffee",
		CreatedBy:      "api-key-1",
	}, nil).Return(domain.Product{
		ID:             "prod-1",
		OrganizationID: "org-1",
		Name:           "Coffee",
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      "api-key-1",
	}, nil)

	req := httptest.NewRequest(http.MethodPost, "/products", strings.NewReader(`{"name":"Coffee"}`))
	req = withProductContext(req, "org-1", "")
	ctx := principal.WithContext(req.Context(), domain.Principal{
		ID:   "api-key-1",
		Kind: domain.PrincipalKind("api_key"),
	})
	req = req.WithContext(ctx)

	response := httptest.NewRecorder()
	newProductRouter(NewHandler(service)).ServeHTTP(response, req)

	require.Equal(t, http.StatusCreated, response.Code)
}

func TestHandler_List(t *testing.T) {
	failure := errors.New("storage failed")
	products := []domain.Product{{ID: "prod-1", OrganizationID: "org-1", Name: "Iced Latte", Status: domain.CatalogueStatusActive, CreatedBy: "user-1"}}

	for _, tt := range []struct {
		name       string
		orgID      string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "lists products", orgID: "org-1", call: true, wantStatus: http.StatusOK},
		{name: "missing organization context", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "service failure", orgID: "org-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products", nil)
			req = withProductContext(req, tt.orgID, "user-1")
			if tt.call {
				service.EXPECT().List(gomock.Any(), "org-1").Return(products, tt.err)
			}

			response := httptest.NewRecorder()
			newProductRouter(NewHandler(service)).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
			if tt.wantStatus == http.StatusOK {
				require.JSONEq(t, `{"data":[{"id":"prod-1","organization_id":"org-1","name":"Iced Latte","status":"active","created_by":"user-1"}]}`, response.Body.String())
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

	for _, tt := range []struct {
		name       string
		orgID      string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "gets product", orgID: "org-1", call: true, wantStatus: http.StatusOK},
		{name: "missing organization context", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "not found", orgID: "org-1", call: true, err: domain.ErrProductNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "service failure", orgID: "org-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodGet, "/products/prod-1", nil)
			req = withProductContext(req, tt.orgID, "user-1")
			if tt.call {
				service.EXPECT().Find(gomock.Any(), "org-1", "prod-1").Return(p, tt.err)
			}

			response := httptest.NewRecorder()
			newProductRouter(NewHandler(service)).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
		})
	}
}

func TestHandler_Update(t *testing.T) {
	failure := errors.New("storage failed")
	updated := domain.Product{ID: "prod-1", OrganizationID: "org-1", Name: "Latte", Status: domain.CatalogueStatusInactive, CreatedBy: "user-1"}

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
		{name: "updates product", orgID: "org-1", userID: "user-1", body: `{"name":"Latte","status":"inactive"}`, call: true, wantStatus: http.StatusOK},
		{name: "missing organization context", userID: "user-1", body: `{"name":"Latte","status":"inactive"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing principal context", orgID: "org-1", body: `{"name":"Latte","status":"inactive"}`, wantStatus: http.StatusUnauthorized, wantCode: "INVALID_CREDENTIALS"},
		{name: "invalid json", orgID: "org-1", userID: "user-1", body: `{`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing status", orgID: "org-1", userID: "user-1", body: `{"name":"Latte"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "not found", orgID: "org-1", userID: "user-1", body: `{"name":"Latte","status":"inactive"}`, call: true, err: domain.ErrProductNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "service failure", orgID: "org-1", userID: "user-1", body: `{"name":"Latte","status":"inactive"}`, call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPatch, "/products/prod-1", strings.NewReader(tt.body))
			req = withProductContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().Update(gomock.Any(), domain.Product{
					ID:             "prod-1",
					OrganizationID: "org-1",
					Name:           "Latte",
					Status:         domain.CatalogueStatusInactive,
				}, tt.userID).DoAndReturn(func(_ context.Context, _ domain.Product, _ string) (domain.Product, error) {
					return updated, tt.err
				})
			}

			response := httptest.NewRecorder()
			newProductRouter(NewHandler(service)).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
		})
	}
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
		{name: "soft deletes product", orgID: "org-1", userID: "user-1", call: true, wantStatus: http.StatusNoContent},
		{name: "missing organization context", userID: "user-1", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing principal context", orgID: "org-1", wantStatus: http.StatusUnauthorized, wantCode: "INVALID_CREDENTIALS"},
		{name: "not found", orgID: "org-1", userID: "user-1", call: true, err: domain.ErrProductNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "service failure", orgID: "org-1", userID: "user-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1", nil)
			req = withProductContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", tt.userID).Return(tt.err)
			}

			response := httptest.NewRecorder()
			newProductRouter(NewHandler(service)).ServeHTTP(response, req)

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
		{name: "permanently deletes soft-deleted product", orgID: "org-1", userID: "user-1", call: true, wantStatus: http.StatusNoContent},
		{name: "missing organization context", userID: "user-1", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing principal context", orgID: "org-1", wantStatus: http.StatusUnauthorized, wantCode: "INVALID_CREDENTIALS"},
		{name: "not found", orgID: "org-1", userID: "user-1", call: true, err: domain.ErrProductNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "not soft deleted", orgID: "org-1", userID: "user-1", call: true, err: domain.ErrProductNotSoftDeleted, wantStatus: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "service failure", orgID: "org-1", userID: "user-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1/permanent", nil)
			req = withProductContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", tt.userID).Return(tt.err)
			}

			response := httptest.NewRecorder()
			newProductRouter(NewHandler(service)).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
		})
	}
}
