package category_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/category/mock"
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

func TestHandler_ListIsOrganizationScoped(t *testing.T) {
	// Given
	ctrl := gomock.NewController(t)
	mockService := mock.NewMockService(ctrl)
	categories := []domain.Category{{ID: "cat-1", OrganizationID: "org-1", Name: "Beverages"}}
	mockService.EXPECT().List(gomock.Any(), "org-1").Return(categories, nil)
	server := testutil.NewCategoryRouter(mockService)
	req := httptest.NewRequest(http.MethodGet, "/categories", nil)
	req = testutil.WithCatalogueContext(req, "org-1", "")
	response := httptest.NewRecorder()

	// When
	server.ServeHTTP(response, req)

	// Then
	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), "cat-1")
}

func TestHandler_MissingOrganizationContext(t *testing.T) {
	// Given
	ctrl := gomock.NewController(t)
	server := testutil.NewCategoryRouter(mock.NewMockService(ctrl))
	req := httptest.NewRequest(http.MethodGet, "/categories", nil)
	response := httptest.NewRecorder()

	// When
	server.ServeHTTP(response, req)

	// Then
	require.Equal(t, http.StatusBadRequest, response.Code)
}
