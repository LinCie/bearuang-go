package variant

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
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=handler.go -destination=mock/service.go -package=mock -mock_names=Service=MockService

type Service interface {
	Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error)
	ListByProductPaginated(ctx context.Context, organizationID, productID string, params pagination.Params) (pagination.Result[domain.ProductVariant], error)
	Find(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error)
	Update(ctx context.Context, variant domain.ProductVariant, actorID string) (domain.ProductVariant, error)
	SoftDelete(ctx context.Context, organizationID, productID, variantID, actorID string) error
	PermanentDelete(ctx context.Context, organizationID, productID, variantID, actorID string) error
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

	request, err := httpx.DecodeJSON[CreateProductVariantRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	variant := request.ToDomain()
	variant.OrganizationID = orgID
	variant.ProductID = chi.URLParam(r, "productID")
	variant.CreatedBy = currentPrincipal.ID
	created, err := h.service.Create(r.Context(), variant)
	if err != nil {
		respondServiceError(w, err, "failed to create product variant")
		return
	}

	httpx.RespondData(w, http.StatusCreated, ToResponse(created))
}

func (h *handler) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}

	params, err := pagination.Parse(r.URL.Query())
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	page, err := h.service.ListByProductPaginated(r.Context(), orgID, chi.URLParam(r, "productID"), params)
	if err != nil {
		respondServiceError(w, err, "failed to list product variants")
		return
	}

	response := make([]ProductVariantResponse, 0, len(page.Data))
	for _, v := range page.Data {
		response = append(response, ToResponse(v))
	}
	metadata := pagination.Metadata{Limit: params.Limit, Offset: params.Offset, Total: page.Total}
	httpx.RespondDataWithPagination(w, response, metadata)
}

func (h *handler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}

	v, err := h.service.Find(r.Context(), orgID, chi.URLParam(r, "productID"), chi.URLParam(r, "id"))
	if err != nil {
		respondServiceError(w, err, "failed to retrieve product variant")
		return
	}

	httpx.RespondData(w, http.StatusOK, ToResponse(v))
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

	request, err := httpx.DecodeJSON[UpdateProductVariantRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	variant := request.ToDomain()
	variant.ID = chi.URLParam(r, "id")
	variant.OrganizationID = orgID
	variant.ProductID = chi.URLParam(r, "productID")
	updated, err := h.service.Update(r.Context(), variant, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to update product variant")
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

	if err := h.service.SoftDelete(r.Context(), orgID, chi.URLParam(r, "productID"), chi.URLParam(r, "id"), currentPrincipal.ID); err != nil {
		respondServiceError(w, err, "failed to delete product variant")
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

	if err := h.service.PermanentDelete(r.Context(), orgID, chi.URLParam(r, "productID"), chi.URLParam(r, "id"), currentPrincipal.ID); err != nil {
		respondServiceError(w, err, "failed to permanently delete product variant")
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
	case errors.Is(err, domain.ErrProductNotFound), errors.Is(err, domain.ErrProductVariantNotFound):
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrProductVariantSKUConflict), errors.Is(err, domain.ErrProductVariantNotSoftDeleted), errors.Is(err, domain.ErrStockConflict):
		httpx.RespondError(w, http.StatusConflict, "CONFLICT", err.Error())
	default:
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", fallbackMessage)
	}
}
