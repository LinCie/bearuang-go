package middleware

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"bearuang/internal/domain"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/principal"
	"bearuang/internal/platform/httpx"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=organization.go -destination=mock/organization.go -package=mock -mock_names=organizationMemberService=MockOrganizationMemberService

type organizationMemberService interface {
	Find(ctx context.Context, organizationID, userID string) (domain.OrganizationMember, error)
}

func WithOrganization(service organizationMemberService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			organizationID := r.Header.Get("X-Organization-ID")
			if organizationID == "" {
				httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "X-Organization-ID is required")
				return
			}
			if !isUUID(organizationID) {
				httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "X-Organization-ID must be a valid UUID")
				return
			}

			user, ok := principal.FromContext(r.Context())
			if !ok {
				httpx.RespondError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
				return
			}

			_, err := service.Find(r.Context(), organizationID, user.ID)
			if errors.Is(err, domain.ErrOrganizationMemberNotFound) {
				httpx.RespondError(w, http.StatusForbidden, "FORBIDDEN", "user is not a member of this organization")
				return
			}
			if err != nil {
				httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to verify organization membership")
				return
			}

			ctx := organizationcontext.WithContext(r.Context(), organizationID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func isUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}

	compact := strings.ReplaceAll(value, "-", "")
	_, err := hex.DecodeString(compact)
	return err == nil
}
