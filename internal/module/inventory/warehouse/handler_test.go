package warehouse_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/inventory/warehouse/mock"
	"bearuang/internal/pagination"
	"bearuang/tests/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Create(t *testing.T) {
	orgID := "org-1"
	userID := "user-1"
	expectedInput := domain.Warehouse{OrganizationID: orgID, Name: "Main Warehouse"}
	created := expectedInput
	created.ID = "wh-1"

	tests := []struct {
		name       string
		orgID      string
		userID     string
		body       string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantBody   string
	}{
		{
			name:   "creates a warehouse and returns 201",
			orgID:  orgID,
			userID: userID,
			body:   `{"name":"Main Warehouse"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), expectedInput, userID).Return(created, nil)
			},
			wantStatus: http.StatusCreated,
			wantBody:   `"id":"wh-1"`,
		},
		{
			name:       "rejects missing organization context",
			orgID:      "",
			userID:     userID,
			body:       `{"name":"Main Warehouse"}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   "X-Organization-ID",
		},
		{
			name:       "rejects missing principal context",
			orgID:      orgID,
			userID:     "",
			body:       `{"name":"Main Warehouse"}`,
			wantStatus: http.StatusUnauthorized,
			wantBody:   "INVALID_CREDENTIALS",
		},
		{
			name:       "rejects missing name field",
			orgID:      orgID,
			userID:     userID,
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   "BAD_REQUEST",
		},
		{
			name:   "maps invalid input error to 400",
			orgID:  orgID,
			userID: userID,
			body:   `{"name":"   "}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), domain.Warehouse{OrganizationID: orgID, Name: "   "}, userID).Return(domain.Warehouse{}, domain.ErrWarehouseInvalidInput)
			},
			wantStatus: http.StatusBadRequest,
			wantBody:   "BAD_REQUEST",
		},
		{
			name:   "maps unexpected error to 500",
			orgID:  orgID,
			userID: userID,
			body:   `{"name":"Main Warehouse"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Create(gomock.Any(), expectedInput, userID).Return(domain.Warehouse{}, errors.New("boom"))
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
			server := testutil.NewWarehouseRouter(mockService)
			req := httptest.NewRequest(http.MethodPost, "/warehouses", strings.NewReader(tc.body))
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			response := httptest.NewRecorder()

			// When
			server.ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			assert.Contains(t, response.Body.String(), tc.wantBody)
		})
	}
}

func TestHandler_List(t *testing.T) {
	orgID := "org-1"
	defaultParams := pagination.Params{Limit: pagination.DefaultLimit, Offset: pagination.DefaultOffset}
	customParams := pagination.Params{Limit: 5, Offset: 10, Search: "hub"}
	page := pagination.Result[domain.Warehouse]{
		Data:  []domain.Warehouse{{ID: "wh-1", OrganizationID: orgID, Name: "Main Hub"}},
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
			name:   "returns paginated warehouses with default parameters",
			orgID:  orgID,
			target: "/warehouses",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().List(gomock.Any(), orgID, defaultParams).Return(page, nil)
			},
			wantStatus: http.StatusOK,
			wantBody:   `"total":1`,
		},
		{
			name:   "passes limit, offset, and search query parameters",
			orgID:  orgID,
			target: "/warehouses?limit=5&offset=10&search=hub",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().List(gomock.Any(), orgID, customParams).Return(page, nil)
			},
			wantStatus: http.StatusOK,
			wantBody:   `"limit":5`,
		},
		{
			name:       "rejects invalid pagination parameters",
			orgID:      orgID,
			target:     "/warehouses?limit=0",
			wantStatus: http.StatusBadRequest,
			wantBody:   "BAD_REQUEST",
		},
		{
			name:       "rejects missing organization context",
			orgID:      "",
			target:     "/warehouses",
			wantStatus: http.StatusBadRequest,
			wantBody:   "X-Organization-ID",
		},
		{
			name:   "maps storage failure to 500",
			orgID:  orgID,
			target: "/warehouses",
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().List(gomock.Any(), orgID, defaultParams).Return(pagination.Result[domain.Warehouse]{}, domain.ErrWarehouseStorageFailed)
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
			server := testutil.NewWarehouseRouter(mockService)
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

func TestHandler_Get(t *testing.T) {
	orgID := "org-1"
	warehouseID := "wh-1"
	found := domain.Warehouse{ID: warehouseID, OrganizationID: orgID, Name: "Main Warehouse"}

	tests := []struct {
		name       string
		orgID      string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantBody   string
	}{
		{
			name:  "returns warehouse when found",
			orgID: orgID,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Find(gomock.Any(), orgID, warehouseID).Return(found, nil)
			},
			wantStatus: http.StatusOK,
			wantBody:   `"id":"wh-1"`,
		},
		{
			name:  "maps not found error to 404",
			orgID: orgID,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Find(gomock.Any(), orgID, warehouseID).Return(domain.Warehouse{}, domain.ErrWarehouseNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantBody:   "NOT_FOUND",
		},
		{
			name:  "maps invalid id error to 400",
			orgID: orgID,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Find(gomock.Any(), orgID, warehouseID).Return(domain.Warehouse{}, domain.ErrWarehouseInvalidID)
			},
			wantStatus: http.StatusBadRequest,
			wantBody:   "BAD_REQUEST",
		},
		{
			name:       "rejects missing organization context",
			orgID:      "",
			wantStatus: http.StatusBadRequest,
			wantBody:   "X-Organization-ID",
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
			server := testutil.NewWarehouseRouter(mockService)
			req := httptest.NewRequest(http.MethodGet, "/warehouses/"+warehouseID, nil)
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

func TestHandler_Update(t *testing.T) {
	orgID := "org-1"
	userID := "user-1"
	warehouseID := "wh-1"
	expectedInput := domain.Warehouse{ID: warehouseID, OrganizationID: orgID, Name: "Updated Hub"}

	tests := []struct {
		name       string
		orgID      string
		userID     string
		body       string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantBody   string
	}{
		{
			name:   "updates warehouse and returns 200",
			orgID:  orgID,
			userID: userID,
			body:   `{"name":"Updated Hub"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), expectedInput, userID).Return(expectedInput, nil)
			},
			wantStatus: http.StatusOK,
			wantBody:   `"name":"Updated Hub"`,
		},
		{
			name:       "rejects missing name field",
			orgID:      orgID,
			userID:     userID,
			body:       `{}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   "BAD_REQUEST",
		},
		{
			name:       "rejects missing organization context",
			orgID:      "",
			userID:     userID,
			body:       `{"name":"Updated Hub"}`,
			wantStatus: http.StatusBadRequest,
			wantBody:   "X-Organization-ID",
		},
		{
			name:       "rejects missing principal context",
			orgID:      orgID,
			userID:     "",
			body:       `{"name":"Updated Hub"}`,
			wantStatus: http.StatusUnauthorized,
			wantBody:   "INVALID_CREDENTIALS",
		},
		{
			name:   "maps not found error to 404",
			orgID:  orgID,
			userID: userID,
			body:   `{"name":"Updated Hub"}`,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().Update(gomock.Any(), expectedInput, userID).Return(domain.Warehouse{}, domain.ErrWarehouseNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantBody:   "NOT_FOUND",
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
			server := testutil.NewWarehouseRouter(mockService)
			req := httptest.NewRequest(http.MethodPatch, "/warehouses/"+warehouseID, strings.NewReader(tc.body))
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			response := httptest.NewRecorder()

			// When
			server.ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			assert.Contains(t, response.Body.String(), tc.wantBody)
		})
	}
}

func TestHandlerStockConflict(t *testing.T) {
	for _, suffix := range []string{"", "/permanent"} {
		svc := mock.NewMockService(gomock.NewController(t))
		if suffix == "" {
			svc.EXPECT().SoftDelete(gomock.Any(), "org", "warehouse", "actor").Return(domain.ErrStockConflict)
		} else {
			svc.EXPECT().PermanentDelete(gomock.Any(), "org", "warehouse", "actor").Return(domain.ErrStockConflict)
		}
		req := httptest.NewRequest(http.MethodDelete, "/warehouses/warehouse"+suffix, nil)
		w := httptest.NewRecorder()
		testutil.NewWarehouseRouter(svc).ServeHTTP(w, testutil.WithCatalogueContext(req, "org", "actor"))
		require.Equal(t, http.StatusConflict, w.Code)
	}
}

func TestHandler_Delete(t *testing.T) {
	orgID := "org-1"
	userID := "user-1"
	warehouseID := "wh-1"

	tests := []struct {
		name       string
		orgID      string
		userID     string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
	}{
		{
			name:   "soft deletes warehouse and returns 204",
			orgID:  orgID,
			userID: userID,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().SoftDelete(gomock.Any(), orgID, warehouseID, userID).Return(nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "rejects missing organization context",
			orgID:      "",
			userID:     userID,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects missing principal context",
			orgID:      orgID,
			userID:     "",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:   "maps not found error to 404",
			orgID:  orgID,
			userID: userID,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().SoftDelete(gomock.Any(), orgID, warehouseID, userID).Return(domain.ErrWarehouseNotFound)
			},
			wantStatus: http.StatusNotFound,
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
			server := testutil.NewWarehouseRouter(mockService)
			req := httptest.NewRequest(http.MethodDelete, "/warehouses/"+warehouseID, nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			response := httptest.NewRecorder()

			// When
			server.ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
		})
	}
}

func TestHandler_PermanentDelete(t *testing.T) {
	orgID := "org-1"
	userID := "user-1"
	warehouseID := "wh-1"

	tests := []struct {
		name       string
		orgID      string
		userID     string
		setupMock  func(mockService *mock.MockService)
		wantStatus int
		wantBody   string
	}{
		{
			name:   "permanently deletes warehouse and returns 204",
			orgID:  orgID,
			userID: userID,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), orgID, warehouseID, userID).Return(nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:   "maps not soft deleted error to 409",
			orgID:  orgID,
			userID: userID,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), orgID, warehouseID, userID).Return(domain.ErrWarehouseNotSoftDeleted)
			},
			wantStatus: http.StatusConflict,
			wantBody:   "CONFLICT",
		},
		{
			name:   "maps not found error to 404",
			orgID:  orgID,
			userID: userID,
			setupMock: func(mockService *mock.MockService) {
				mockService.EXPECT().PermanentDelete(gomock.Any(), orgID, warehouseID, userID).Return(domain.ErrWarehouseNotFound)
			},
			wantStatus: http.StatusNotFound,
			wantBody:   "NOT_FOUND",
		},
		{
			name:       "rejects missing organization context",
			orgID:      "",
			userID:     userID,
			wantStatus: http.StatusBadRequest,
			wantBody:   "X-Organization-ID",
		},
		{
			name:       "rejects missing principal context",
			orgID:      orgID,
			userID:     "",
			wantStatus: http.StatusUnauthorized,
			wantBody:   "INVALID_CREDENTIALS",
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
			server := testutil.NewWarehouseRouter(mockService)
			req := httptest.NewRequest(http.MethodDelete, "/warehouses/"+warehouseID+"/permanent", nil)
			req = testutil.WithCatalogueContext(req, tc.orgID, tc.userID)
			response := httptest.NewRecorder()

			// When
			server.ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			if tc.wantBody != "" {
				assert.Contains(t, response.Body.String(), tc.wantBody)
			}
		})
	}
}
