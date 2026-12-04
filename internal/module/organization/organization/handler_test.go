package organization

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/organization/organization/mock"
	"bearuang/internal/principal"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Create(t *testing.T) {
	organization := domain.Organization{ID: "org-1", Name: "Acme", Slug: "acme"}
	failure := errors.New("storage failed")

	for _, tt := range []struct {
		name       string
		body       string
		call       bool
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "creates organization", body: `{"name":"Acme","slug":"acme"}`, call: true, wantStatus: http.StatusCreated},
		{name: "invalid json", body: `{`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "missing name", body: `{"slug":"acme"}`, wantStatus: http.StatusBadRequest, wantCode: "BAD_REQUEST"},
		{name: "service failure", body: `{"name":"Acme","slug":"acme"}`, call: true, err: failure, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/organizations", strings.NewReader(tt.body))
			req = req.WithContext(principal.WithContext(req.Context(), domain.Principal{ID: "user-1", Kind: domain.PrincipalKindUser}))
			if tt.call {
				service.EXPECT().Create(req.Context(), domain.Organization{Name: "Acme", Slug: "acme"}, "user-1").Return(organization, tt.err)
			}

			response := httptest.NewRecorder()
			NewHandler(service).Create(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			if tt.wantCode != "" {
				require.Contains(t, response.Body.String(), `"code":"`+tt.wantCode+`"`)
			}
			if tt.wantStatus == http.StatusCreated {
				require.JSONEq(t, `{"data":{"id":"org-1","name":"Acme","slug":"acme"}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_GetDoesNotRequireOrganizationHeader(t *testing.T) {
	organization := domain.Organization{ID: "org-1", Name: "Acme", Slug: "acme"}
	service := mock.NewMockService(gomock.NewController(t))
	req := httptest.NewRequest(http.MethodGet, "/organizations/org-1", nil)
	req = req.WithContext(principal.WithContext(req.Context(), domain.Principal{ID: "user-1", Kind: domain.PrincipalKindUser}))
	service.EXPECT().FindByUser(gomock.Any(), "org-1", "user-1").Return(organization, nil)

	router := chi.NewRouter()
	router.Get("/organizations/{id}", NewHandler(service).Get)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)

	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{"data":{"id":"org-1","name":"Acme","slug":"acme"}}`, response.Body.String())
}
