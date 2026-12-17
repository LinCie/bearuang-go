package organization

import (
	"context"
	"errors"
	"net/http"

	"bearuang/internal/domain"
	"bearuang/internal/principal"
	"bearuang/internal/platform/httpx"

	"github.com/go-chi/chi/v5"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=handler.go -destination=mock/service.go -package=mock -mock_names=Service=MockService

type Service interface {
	Create(ctx context.Context, organization domain.Organization, creatorUserID string) (domain.Organization, error)
	ListByUser(ctx context.Context, userID string) ([]domain.Organization, error)
	FindByUser(ctx context.Context, organizationID, userID string) (domain.Organization, error)
	UpdateByUser(ctx context.Context, organization domain.Organization, userID string) (domain.Organization, error)
	DeleteByUser(ctx context.Context, organizationID, userID string) error
}

type handler struct {
	service Service
}

func NewHandler(service Service) *handler {
	return &handler{service: service}
}

func (h *handler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[CreateRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	organization, err := h.service.Create(r.Context(), domain.Organization{
		Name: request.Name,
		Slug: request.Slug,
	}, userID)
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to create organization")
		return
	}

	httpx.RespondJSON(w, http.StatusCreated, responseFor(organization))
}

func (h *handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	organizations, err := h.service.ListByUser(r.Context(), userID)
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to list organizations")
		return
	}

	response := make([]OrganizationResponse, 0, len(organizations))
	for _, organization := range organizations {
		response = append(response, responseFor(organization))
	}
	httpx.RespondJSON(w, http.StatusOK, response)
}

func (h *handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	organization, err := h.service.FindByUser(r.Context(), chi.URLParam(r, "id"), userID)
	if errors.Is(err, domain.ErrOrganizationNotFound) {
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", "organization not found")
		return
	}
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to retrieve organization")
		return
	}

	httpx.RespondJSON(w, http.StatusOK, responseFor(organization))
}

func (h *handler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[UpdateRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	organization, err := h.service.UpdateByUser(r.Context(), domain.Organization{
		ID:   chi.URLParam(r, "id"),
		Name: request.Name,
		Slug: request.Slug,
	}, userID)
	if errors.Is(err, domain.ErrOrganizationNotFound) {
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", "organization not found")
		return
	}
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to update organization")
		return
	}

	httpx.RespondJSON(w, http.StatusOK, responseFor(organization))
}

func (h *handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	err := h.service.DeleteByUser(r.Context(), chi.URLParam(r, "id"), userID)
	if errors.Is(err, domain.ErrOrganizationNotFound) {
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", "organization not found")
		return
	}
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to delete organization")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func authenticatedUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	user, ok := principal.FromContext(r.Context())
	if !ok || !user.IsUser() {
		httpx.RespondError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
		return "", false
	}
	return user.ID, true
}

func responseFor(organization domain.Organization) OrganizationResponse {
	return OrganizationResponse{
		ID:   organization.ID,
		Name: organization.Name,
		Slug: organization.Slug,
	}
}
