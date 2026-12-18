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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Create(t *testing.T) {
	organization := domain.Organization{ID: "org-1", Name: "Acme", Slug: "acme"}
	failure := errors.New("storage failed")

	tests := []struct {
		name       string
		body       string
		setupMock  func(mockService *mock.MockService, req *http.Request)
		wantStatus int
		wantCode   string
	}{
		{
			name: "creates organization",
			body: `{"name":"Acme","slug":"acme"}`,
			setupMock: func(mockService *mock.MockService, req *http.Request) {
				mockService.EXPECT().Create(req.Context(), domain.Organization{Name: "Acme", Slug: "acme"}, "user-1").Return(organization, nil)
			},
			wantStatus: http.StatusCreated,
		},
		{
			name:       "invalid json",
			body:       `{`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "missing name",
			body:       `{"slug":"acme"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name: "service failure",
			body: `{"name":"Acme","slug":"acme"}`,
			setupMock: func(mockService *mock.MockService, req *http.Request) {
				mockService.EXPECT().Create(req.Context(), domain.Organization{Name: "Acme", Slug: "acme"}, "user-1").Return(organization, failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/organizations", strings.NewReader(tc.body))
			req = req.WithContext(principal.WithContext(req.Context(), domain.Principal{ID: "user-1", Kind: domain.PrincipalKindUser}))
			if tc.setupMock != nil {
				tc.setupMock(mockService, req)
			}

			response := httptest.NewRecorder()

			// When
			NewHandler(mockService).Create(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantCode != "" {
				assert.Contains(t, response.Body.String(), `"code":"`+tc.wantCode+`"`)
			}
			if tc.wantStatus == http.StatusCreated {
				assert.JSONEq(t, `{"data":{"id":"org-1","name":"Acme","slug":"acme"}}`, response.Body.String())
			}
		})
	}
}

func TestHandler_GetDoesNotRequireOrganizationHeader(t *testing.T) {
	organization := domain.Organization{ID: "org-1", Name: "Acme", Slug: "acme"}
	// Given
	mockService := mock.NewMockService(gomock.NewController(t))
	req := httptest.NewRequest(http.MethodGet, "/organizations/org-1", nil)
	req = req.WithContext(principal.WithContext(req.Context(), domain.Principal{ID: "user-1", Kind: domain.PrincipalKindUser}))
	mockService.EXPECT().FindByUser(gomock.Any(), "org-1", "user-1").Return(organization, nil)

	router := chi.NewRouter()
	router.Get("/organizations/{id}", NewHandler(mockService).Get)
	response := httptest.NewRecorder()

	// When
	router.ServeHTTP(response, req)

	// Then
	require.Equal(t, http.StatusOK, response.Code)
	assert.JSONEq(t, `{"data":{"id":"org-1","name":"Acme","slug":"acme"}}`, response.Body.String())
}
