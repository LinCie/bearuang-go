package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/middleware/mock"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/principal"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestWithOrganization(t *testing.T) {
	const organizationID = "018f47a2-7b3c-7d10-9b24-3d5f0f6d8012"
	storageErr := errors.New("member storage failed")

	tests := []struct {
		name          string
		header        string
		authenticated bool
		setupMock     func(mockService *mock.MockOrganizationMemberService)
		wantStatus    int
		wantNext      bool
	}{
		{
			name:          "valid member",
			header:        organizationID,
			authenticated: true,
			setupMock: func(mockService *mock.MockOrganizationMemberService) {
				mockService.EXPECT().Find(gomock.Any(), organizationID, "user-1").Return(domain.OrganizationMember{}, nil)
			},
			wantStatus: http.StatusNoContent,
			wantNext:   true,
		},
		{
			name:          "missing organization id",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
		},
		{
			name:          "invalid organization id",
			header:        "not-a-uuid",
			authenticated: true,
			wantStatus:    http.StatusBadRequest,
		},
		{
			name:       "missing authenticated user",
			header:     organizationID,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:          "user is not a member",
			header:        organizationID,
			authenticated: true,
			setupMock: func(mockService *mock.MockOrganizationMemberService) {
				mockService.EXPECT().Find(gomock.Any(), organizationID, "user-1").Return(domain.OrganizationMember{}, domain.ErrOrganizationMemberNotFound)
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:          "membership lookup fails",
			header:        organizationID,
			authenticated: true,
			setupMock: func(mockService *mock.MockOrganizationMemberService) {
				mockService.EXPECT().Find(gomock.Any(), organizationID, "user-1").Return(domain.OrganizationMember{}, storageErr)
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockOrganizationMemberService(gomock.NewController(t))
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				id, ok := organizationcontext.FromContext(r.Context())
				require.True(t, ok)
				require.Equal(t, organizationID, id)
				w.WriteHeader(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.header != "" {
				req.Header.Set("X-Organization-ID", tc.header)
			}
			if tc.authenticated {
				req = req.WithContext(principal.WithContext(req.Context(), domain.Principal{ID: "user-1", Kind: domain.PrincipalKindUser}))
			}
			response := httptest.NewRecorder()

			// When
			WithOrganization(mockService)(next).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			require.Equal(t, tc.wantNext, called)
		})
	}
}
