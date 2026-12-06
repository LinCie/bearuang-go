package variant

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/variant/mock"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/principal"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func withVariantContext(req *http.Request, orgID, userID string) *http.Request {
	ctx := req.Context()
	if orgID != "" {
		ctx = organizationcontext.WithContext(ctx, orgID)
	}
	if userID != "" {
		ctx = principal.WithContext(ctx, domain.Principal{ID: userID, Kind: domain.PrincipalKindUser})
	}
	return req.WithContext(ctx)
}

func newVariantRouter(h *handler) http.Handler {
	r := chi.NewRouter()
	r.Post("/products/{productID}/variants", h.Create)
	r.Get("/products/{productID}/variants", h.List)
	r.Get("/products/{productID}/variants/{id}", h.Get)
	r.Patch("/products/{productID}/variants/{id}", h.Update)
	r.Delete("/products/{productID}/variants/{id}", h.Delete)
	r.Delete("/products/{productID}/variants/{id}/permanent", h.PermanentDelete)
	return r
}

func TestHandler_Create(t *testing.T) {
	failure := errors.New("storage failed")
	created := domain.ProductVariant{
		ID:             "var-1",
		OrganizationID: "org-1",
		ProductID:      "prod-1",
		Name:           "Large",
		Price:          15000,
		Currency:       "IDR",
		Stock:          10,
		SKU:            "coffee-large",
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      "user-1",
	}

	for _, tt := range []struct {
		name       string
		orgID      string
		userID     string
		body       string
		call       bool
		expected   domain.ProductVariant
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:   "creates variant",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Large","price":15000,"stock":10,"sku":"coffee-large"}`,
			call:   true,
			expected: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Price:          15000,
				Stock:          10,
				SKU:            "coffee-large",
				CreatedBy:      "user-1",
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
			name:   "product not found",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Large","price":15000,"stock":10,"sku":"coffee-large"}`,
			call:   true,
			expected: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Price:          15000,
				Stock:          10,
				SKU:            "coffee-large",
				CreatedBy:      "user-1",
			},
			err:        domain.ErrProductNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "NOT_FOUND",
		},
		{
			name:   "sku conflict",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Large","price":15000,"stock":10,"sku":"coffee-large"}`,
			call:   true,
			expected: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Price:          15000,
				Stock:          10,
				SKU:            "coffee-large",
				CreatedBy:      "user-1",
			},
			err:        domain.ErrProductVariantSKUConflict,
			wantStatus: http.StatusConflict,
			wantCode:   "CONFLICT",
		},
		{
			name:   "service failure",
			orgID:  "org-1",
			userID: "user-1",
			body:   `{"name":"Large","price":15000,"stock":10,"sku":"coffee-large"}`,
			call:   true,
			expected: domain.ProductVariant{
				OrganizationID: "org-1",
				ProductID:      "prod-1",
				Name:           "Large",
				Price:          15000,
				Stock:          10,
				SKU:            "coffee-large",
				CreatedBy:      "user-1",
			},
			err:        failure,
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/products/prod-1/variants", strings.NewReader(tt.body))
			req = withVariantContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().Create(gomock.Any(), tt.expected).Return(created, tt.err)
			}

			response := httptest.NewRecorder()
			newVariantRouter(NewHandler(service)).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
			if tt.wantStatus == http.StatusCreated {
				require.JSONEq(t, `{"data":{"id":"var-1","product_id":"prod-1","name":"Large","price":15000,"currency":"IDR","stock":10,"sku":"coffee-large","status":"active","created_by":"user-1"}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_CreateWithNonUserPrincipal(t *testing.T) {
	service := mock.NewMockService(gomock.NewController(t))
	service.EXPECT().Create(gomock.Any(), domain.ProductVariant{
		OrganizationID: "org-1",
		ProductID:      "prod-1",
		Name:           "Large",
		Price:          15000,
		Stock:          10,
		SKU:            "coffee-large",
		CreatedBy:      "api-key-1",
	}).Return(domain.ProductVariant{
		ID:             "var-1",
		OrganizationID: "org-1",
		ProductID:      "prod-1",
		Name:           "Large",
		Price:          15000,
		Currency:       "IDR",
		Stock:          10,
		SKU:            "coffee-large",
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      "api-key-1",
	}, nil)

	req := httptest.NewRequest(http.MethodPost, "/products/prod-1/variants", strings.NewReader(`{"name":"Large","price":15000,"stock":10,"sku":"coffee-large"}`))
	req = withVariantContext(req, "org-1", "")
	ctx := principal.WithContext(req.Context(), domain.Principal{
		ID:   "api-key-1",
		Kind: domain.PrincipalKind("api_key"),
	})
	req = req.WithContext(ctx)

	response := httptest.NewRecorder()
	newVariantRouter(NewHandler(service)).ServeHTTP(response, req)

	require.Equal(t, http.StatusCreated, response.Code)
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
			req = withVariantContext(req, tt.orgID, "user-1")
			if tt.call {
				service.EXPECT().ListByProduct(gomock.Any(), "org-1", "prod-1").Return(variants, tt.err)
			}

			response := httptest.NewRecorder()
			newVariantRouter(NewHandler(service)).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
			if tt.wantStatus == http.StatusOK {
				require.JSONEq(t, `{"data":[{"id":"var-1","product_id":"prod-1","name":"Regular","price":0,"currency":"IDR","stock":0,"sku":"regular","status":"active","created_by":"user-1"}]}`, response.Body.String())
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
			req = withVariantContext(req, tt.orgID, "user-1")
			if tt.call {
				service.EXPECT().Find(gomock.Any(), "org-1", "prod-1", "var-1").Return(v, tt.err)
			}

			response := httptest.NewRecorder()
			newVariantRouter(NewHandler(service)).ServeHTTP(response, req)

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
		{name: "missing status", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "not found", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, call: true, err: domain.ErrProductVariantNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "sku conflict", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, call: true, err: domain.ErrProductVariantSKUConflict, wantStatus: http.StatusConflict, wantCode: "CONFLICT"},
		{name: "service failure", orgID: "org-1", userID: "user-1", body: `{"name":"Large","price":20000,"stock":5,"sku":"large","status":"inactive"}`, call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPatch, "/products/prod-1/variants/var-1", strings.NewReader(tt.body))
			req = withVariantContext(req, tt.orgID, tt.userID)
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
			newVariantRouter(NewHandler(service)).ServeHTTP(response, req)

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
		{name: "soft deletes variant", orgID: "org-1", userID: "user-1", call: true, wantStatus: http.StatusNoContent},
		{name: "missing organization context", userID: "user-1", wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing principal context", orgID: "org-1", wantStatus: http.StatusUnauthorized, wantCode: "INVALID_CREDENTIALS"},
		{name: "not found", orgID: "org-1", userID: "user-1", call: true, err: domain.ErrProductVariantNotFound, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "service failure", orgID: "org-1", userID: "user-1", call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodDelete, "/products/prod-1/variants/var-1", nil)
			req = withVariantContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().SoftDelete(gomock.Any(), "org-1", "prod-1", "var-1", tt.userID).Return(tt.err)
			}

			response := httptest.NewRecorder()
			newVariantRouter(NewHandler(service)).ServeHTTP(response, req)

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
			req = withVariantContext(req, tt.orgID, tt.userID)
			if tt.call {
				service.EXPECT().PermanentDelete(gomock.Any(), "org-1", "prod-1", "var-1", tt.userID).Return(tt.err)
			}

			response := httptest.NewRecorder()
			newVariantRouter(NewHandler(service)).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
		})
	}
}
