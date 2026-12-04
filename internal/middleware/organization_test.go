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

	for _, tt := range []struct {
		name          string
		header        string
		authenticated bool
		memberErr     error
		wantStatus    int
		wantNext      bool
	}{
		{name: "valid member", header: organizationID, authenticated: true, wantStatus: http.StatusNoContent, wantNext: true},
		{name: "missing organization id", authenticated: true, wantStatus: http.StatusBadRequest},
		{name: "invalid organization id", header: "not-a-uuid", authenticated: true, wantStatus: http.StatusBadRequest},
		{name: "missing authenticated user", header: organizationID, wantStatus: http.StatusUnauthorized},
		{name: "user is not a member", header: organizationID, authenticated: true, memberErr: domain.ErrOrganizationMemberNotFound, wantStatus: http.StatusForbidden},
		{name: "membership lookup fails", header: organizationID, authenticated: true, memberErr: storageErr, wantStatus: http.StatusInternalServerError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockOrganizationMemberService(gomock.NewController(t))
			if tt.authenticated && tt.header == organizationID {
				service.EXPECT().Find(gomock.Any(), organizationID, "user-1").Return(domain.OrganizationMember{}, tt.memberErr)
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
			if tt.header != "" {
				req.Header.Set("X-Organization-ID", tt.header)
			}
			if tt.authenticated {
				req = req.WithContext(principal.WithContext(req.Context(), domain.Principal{ID: "user-1", Kind: domain.PrincipalKindUser}))
			}
			response := httptest.NewRecorder()

			WithOrganization(service)(next).ServeHTTP(response, req)

			require.Equal(t, tt.wantStatus, response.Code)
			require.Equal(t, tt.wantNext, called)
		})
	}
}
