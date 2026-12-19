package httpx

import (
	"net/http"

	"bearuang/internal/domain"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/principal"
)

func OrganizationIDFromContext(w http.ResponseWriter, r *http.Request) (string, bool) {
	organizationID, ok := organizationcontext.FromContext(r.Context())
	if !ok {
		RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "X-Organization-ID is required")
		return "", false
	}
	return organizationID, true
}

func AuthenticatedPrincipal(w http.ResponseWriter, r *http.Request) (domain.Principal, bool) {
	currentPrincipal, ok := principal.FromContext(r.Context())
	if !ok {
		RespondError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
		return domain.Principal{}, false
	}
	return currentPrincipal, true
}
