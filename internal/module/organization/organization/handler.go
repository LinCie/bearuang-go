package organization

import (
	"context"
	"errors"
	"net/http"

	"bearuang/internal/domain"
	"bearuang/internal/platform/httpx"
	"bearuang/internal/principal"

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

	request, err := httpx.DecodeJSON[CreateOrganizationRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	organization, err := h.service.Create(r.Context(), request.ToDomain(), userID)
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to create organization")
		return
	}

	httpx.RespondData(w, http.StatusCreated, ToResponse(organization))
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
		response = append(response, ToResponse(organization))
	}
	httpx.RespondData(w, http.StatusOK, response)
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

	httpx.RespondData(w, http.StatusOK, ToResponse(organization))
}

func (h *handler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUserID(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[UpdateOrganizationRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	organization := request.ToDomain()
	organization.ID = chi.URLParam(r, "id")
	updated, err := h.service.UpdateByUser(r.Context(), organization, userID)
	if errors.Is(err, domain.ErrOrganizationNotFound) {
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", "organization not found")
		return
	}
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to update organization")
		return
	}

	httpx.RespondData(w, http.StatusOK, ToResponse(updated))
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
