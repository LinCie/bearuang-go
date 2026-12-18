package category

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"bearuang/internal/domain"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/platform/httpx"
	"bearuang/internal/principal"

	"github.com/go-chi/chi/v5"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=handler.go -destination=mock/service.go -package=mock -mock_names=Service=MockService

type Service interface {
	Create(ctx context.Context, category domain.Category, actorID string) (domain.Category, error)
	List(ctx context.Context, organizationID string) ([]domain.Category, error)
	Find(ctx context.Context, organizationID, categoryID string) (domain.Category, error)
	Update(ctx context.Context, category domain.Category, actorID string) (domain.Category, error)
	Delete(ctx context.Context, organizationID, categoryID, actorID string) error
}

type handler struct {
	service Service
}

func NewHandler(service Service) *handler {
	return &handler{service: service}
}

func (h *handler) Create(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := authenticatedPrincipal(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[CreateRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	created, err := h.service.Create(r.Context(), domain.Category{
		OrganizationID: organizationID,
		Name:           request.Name,
		ParentID:       request.ParentID,
	}, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to create category")
		return
	}

	httpx.RespondJSON(w, http.StatusCreated, responseFor(created))
}

func (h *handler) List(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}

	categories, err := h.service.List(r.Context(), organizationID)
	if err != nil {
		respondServiceError(w, err, "failed to list categories")
		return
	}

	response := make([]CategoryResponse, 0, len(categories))
	for _, category := range categories {
		response = append(response, responseFor(category))
	}
	httpx.RespondJSON(w, http.StatusOK, response)
}

func (h *handler) Get(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}

	category, err := h.service.Find(r.Context(), organizationID, chi.URLParam(r, "categoryID"))
	if err != nil {
		respondServiceError(w, err, "failed to retrieve category")
		return
	}

	httpx.RespondJSON(w, http.StatusOK, responseFor(category))
}

func (h *handler) Update(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := authenticatedPrincipal(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[UpdateRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if len(request.ParentID) == 0 {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "parent_id is required")
		return
	}

	parentID, err := parentIDFromRequest(request.ParentID)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "parent_id must be a UUID or null")
		return
	}

	updated, err := h.service.Update(r.Context(), domain.Category{
		ID:             chi.URLParam(r, "categoryID"),
		OrganizationID: organizationID,
		Name:           request.Name,
		ParentID:       parentID,
	}, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to update category")
		return
	}

	httpx.RespondJSON(w, http.StatusOK, responseFor(updated))
}

func (h *handler) Delete(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := authenticatedPrincipal(w, r)
	if !ok {
		return
	}

	if err := h.service.Delete(
		r.Context(),
		organizationID,
		chi.URLParam(r, "categoryID"),
		currentPrincipal.ID,
	); err != nil {
		respondServiceError(w, err, "failed to delete category")
		return
	}

	httpx.RespondNoContent(w)
}

func parentIDFromRequest(value json.RawMessage) (*string, error) {
	if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
		return nil, nil
	}

	var parentID string
	if err := json.Unmarshal(value, &parentID); err != nil {
		return nil, err
	}
	return &parentID, nil
}

func organizationIDFromContext(w http.ResponseWriter, r *http.Request) (string, bool) {
	organizationID, ok := organizationcontext.FromContext(r.Context())
	if !ok {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "X-Organization-ID is required")
		return "", false
	}
	return organizationID, true
}

func authenticatedPrincipal(w http.ResponseWriter, r *http.Request) (domain.Principal, bool) {
	currentPrincipal, ok := principal.FromContext(r.Context())
	if !ok {
		httpx.RespondError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
		return domain.Principal{}, false
	}
	return currentPrincipal, true
}

func respondServiceError(w http.ResponseWriter, err error, fallbackMessage string) {
	switch {
	case errors.Is(err, domain.ErrCategoryNotFound):
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrCategoryConflict), errors.Is(err, domain.ErrCategoryNotEmpty):
		httpx.RespondError(w, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, domain.ErrCategoryInvalidInput), errors.Is(err, domain.ErrCategoryInvalidID):
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
	default:
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", fallbackMessage)
	}
}
