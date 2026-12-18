package product

import (
	"context"
	"errors"
	"net/http"

	"bearuang/internal/domain"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/httpx"
	"bearuang/internal/principal"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
)

var listValidator = validator.New()

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=handler.go -destination=mock/service.go -package=mock -mock_names=Service=MockService

type Service interface {
	Create(ctx context.Context, product domain.Product, variants []domain.ProductVariant) (domain.Product, error)
	List(ctx context.Context, organizationID string, params ListParams) (pagination.Result[domain.Product], error)
	Find(ctx context.Context, organizationID, productID string) (domain.Product, error)
	Update(ctx context.Context, product domain.Product, actorID string) (domain.Product, error)
	SoftDelete(ctx context.Context, organizationID, productID, actorID string) error
	PermanentDelete(ctx context.Context, organizationID, productID, actorID string) error
}

type handler struct {
	service Service
}

func NewHandler(service Service) *handler {
	return &handler{service: service}
}

func (h *handler) Create(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := authenticatedPrincipal(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[CreateProductRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	product, variants := request.ToDomain()
	product.OrganizationID = orgID
	product.CreatedBy = currentPrincipal.ID
	created, err := h.service.Create(r.Context(), product, variants)
	if err != nil {
		respondServiceError(w, err, "failed to create product")
		return
	}

	httpx.RespondData(w, http.StatusCreated, ToResponse(created))
}

func (h *handler) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}

	query := r.URL.Query()
	params, err := pagination.Parse(query)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	categoryID := query.Get("category_id")
	if query.Has("category_id") && listValidator.Var(categoryID, "uuid_rfc4122") != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "category_id must be a valid UUID")
		return
	}

	page, err := h.service.List(r.Context(), orgID, ListParams{Params: params, CategoryID: categoryID})
	if err != nil {
		respondServiceError(w, err, "failed to list products")
		return
	}

	response := make([]ProductResponse, 0, len(page.Data))
	for _, p := range page.Data {
		response = append(response, ToResponse(p))
	}
	metadata := pagination.Metadata{Limit: params.Limit, Offset: params.Offset, Total: page.Total}
	httpx.RespondDataWithPagination(w, response, metadata)
}

func (h *handler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}

	p, err := h.service.Find(r.Context(), orgID, chi.URLParam(r, "id"))
	if err != nil {
		respondServiceError(w, err, "failed to retrieve product")
		return
	}

	httpx.RespondData(w, http.StatusOK, ToResponse(p))
}

func (h *handler) Update(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := authenticatedPrincipal(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[UpdateProductRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	product := request.ToDomain()
	product.ID = chi.URLParam(r, "id")
	product.OrganizationID = orgID
	updated, err := h.service.Update(r.Context(), product, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to update product")
		return
	}

	httpx.RespondData(w, http.StatusOK, ToResponse(updated))
}

func (h *handler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := authenticatedPrincipal(w, r)
	if !ok {
		return
	}

	if err := h.service.SoftDelete(r.Context(), orgID, chi.URLParam(r, "id"), currentPrincipal.ID); err != nil {
		respondServiceError(w, err, "failed to delete product")
		return
	}

	httpx.RespondNoContent(w)
}

func (h *handler) PermanentDelete(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := authenticatedPrincipal(w, r)
	if !ok {
		return
	}

	if err := h.service.PermanentDelete(r.Context(), orgID, chi.URLParam(r, "id"), currentPrincipal.ID); err != nil {
		respondServiceError(w, err, "failed to permanently delete product")
		return
	}

	httpx.RespondNoContent(w)
}

func organizationIDFromContext(w http.ResponseWriter, r *http.Request) (string, bool) {
	orgID, ok := organizationcontext.FromContext(r.Context())
	if !ok {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "X-Organization-ID is required")
		return "", false
	}
	return orgID, true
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
	case errors.Is(err, domain.ErrProductNotFound):
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrProductNotSoftDeleted), errors.Is(err, domain.ErrProductVariantSKUConflict):
		httpx.RespondError(w, http.StatusConflict, "CONFLICT", err.Error())
	default:
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", fallbackMessage)
	}
}
