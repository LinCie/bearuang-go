package category

import (
	"context"
	"errors"
	"net/http"

	"bearuang/internal/domain"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/httpx"

	"github.com/go-chi/chi/v5"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=handler.go -destination=mock/service.go -package=mock -mock_names=Service=MockService

type Service interface {
	Create(ctx context.Context, category domain.Category, actorID string) (domain.Category, error)
	List(ctx context.Context, organizationID string, params pagination.Params) (pagination.Result[domain.Category], error)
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
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := httpx.AuthenticatedPrincipal(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[CreateCategoryRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	category := request.ToDomain()
	category.OrganizationID = organizationID
	created, err := h.service.Create(r.Context(), category, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to create category")
		return
	}

	httpx.RespondData(w, http.StatusCreated, ToResponse(created))
}

func (h *handler) List(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}

	params, err := pagination.Parse(r.URL.Query())
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	page, err := h.service.List(r.Context(), organizationID, params)
	if err != nil {
		respondServiceError(w, err, "failed to list categories")
		return
	}

	response := make([]CategoryResponse, 0, len(page.Data))
	for _, category := range page.Data {
		response = append(response, ToResponse(category))
	}
	metadata := pagination.Metadata{Limit: params.Limit, Offset: params.Offset, Total: page.Total}
	httpx.RespondDataWithPagination(w, response, metadata)
}

func (h *handler) Get(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}

	category, err := h.service.Find(r.Context(), organizationID, chi.URLParam(r, "categoryID"))
	if err != nil {
		respondServiceError(w, err, "failed to retrieve category")
		return
	}

	httpx.RespondData(w, http.StatusOK, ToResponse(category))
}

func (h *handler) Update(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := httpx.AuthenticatedPrincipal(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[UpdateCategoryRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	category, err := request.ToDomain()
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	category.ID = chi.URLParam(r, "categoryID")
	category.OrganizationID = organizationID
	updated, err := h.service.Update(r.Context(), category, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to update category")
		return
	}

	httpx.RespondData(w, http.StatusOK, ToResponse(updated))
}

func (h *handler) Delete(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := httpx.AuthenticatedPrincipal(w, r)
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
