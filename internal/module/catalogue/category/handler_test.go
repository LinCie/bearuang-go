package category_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/category/mock"
	"bearuang/internal/pagination"
	"bearuang/tests/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Create(t *testing.T) {
	// Given
	ctrl := gomock.NewController(t)
	mockService := mock.NewMockService(ctrl)
	expectedInput := domain.Category{OrganizationID: "org-1", Name: "Beverages"}
	created := expectedInput
	created.ID = "cat-1"
	mockService.EXPECT().Create(gomock.Any(), expectedInput, "user-1").Return(created, nil)
	server := testutil.NewCategoryRouter(mockService)
	req := httptest.NewRequest(http.MethodPost, "/categories", strings.NewReader(`{"name":"Beverages"}`))
	req = testutil.WithCatalogueContext(req, "org-1", "user-1")
	response := httptest.NewRecorder()

	// When
	server.ServeHTTP(response, req)

	// Then
	require.Equal(t, http.StatusCreated, response.Code)
	assert.Contains(t, response.Body.String(), `"name":"Beverages"`)
}

func TestHandler_List(t *testing.T) {
	orgID := "org-1"
	defaultParams := pagination.Params{Limit: pagination.DefaultLimit, Offset: pagination.DefaultOffset}
	customParams := pagination.Params{Limit: 5, Offset: 10, Search: "bev"}
	page := pagination.Result[domain.Category]{
		Data:  []domain.Category{{ID: "cat-1", OrganizationID: orgID, Name: "Beverages"}},
		Total: 1,
	}

	tests := []struct {
		name       string
		orgID      string
		target     string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantBody   string
	}{
		{
			name:   "returns paginated categories with default parameters",
			orgID:  orgID,
			target: "/categories",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().List(gomock.Any(), orgID, defaultParams).Return(page, nil)
			},
			wantStatus: http.StatusOK,
			wantBody:   `"pagination":{"limit":20,"offset":0,"total":1}`,
		},
		{
			name:   "passes limit, offset, and search query parameters",
			orgID:  orgID,
			target: "/categories?limit=5&offset=10&search=bev",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().List(gomock.Any(), orgID, customParams).Return(page, nil)
			},
			wantStatus: http.StatusOK,
			wantBody:   `"pagination":{"limit":5,"offset":10,"total":1}`,
		},
		{
			name:       "rejects invalid pagination parameters",
			orgID:      orgID,
			target:     "/categories?limit=0",
			wantStatus: http.StatusBadRequest,
			wantBody:   "BAD_REQUEST",
		},
		{
			name:       "rejects missing organization context",
			orgID:      "",
			target:     "/categories",
			wantStatus: http.StatusBadRequest,
			wantBody:   "X-Organization-ID",
		},
		{
			name:   "maps storage failure to 500",
			orgID:  orgID,
			target: "/categories",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().List(gomock.Any(), orgID, defaultParams).Return(pagination.Result[domain.Category]{}, domain.ErrCategoryStorageFailed)
			},
			wantStatus: http.StatusInternalServerError,
			wantBody:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockService := mock.NewMockService(ctrl)
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}
			server := testutil.NewCategoryRouter(mockService)
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, "")
			response := httptest.NewRecorder()

			// When
			server.ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			assert.Contains(t, response.Body.String(), tc.wantBody)
		})
	}
}
