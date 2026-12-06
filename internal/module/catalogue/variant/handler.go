package variant

import (
	"context"
	"errors"
	"net/http"

	"bearuang/internal/domain"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/principal"
	"bearuang/pkg/httpx"

	"github.com/go-chi/chi/v5"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=handler.go -destination=mock/service.go -package=mock -mock_names=Service=MockService

type Service interface {
	Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error)
	ListByProduct(ctx context.Context, organizationID, productID string) ([]domain.ProductVariant, error)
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

	request, err := httpx.DecodeJSON[CreateRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	created, err := h.service.Create(r.Context(), domain.ProductVariant{
		OrganizationID: orgID,
		ProductID:      chi.URLParam(r, "productID"),
		Name:           request.Name,
		Price:          request.Price,
		Currency:       request.Currency,
		Stock:          request.Stock,
		SKU:            request.SKU,
		Status:         request.Status,
		CreatedBy:      currentPrincipal.ID,
	})
	if err != nil {
		respondServiceError(w, err, "failed to create product variant")
		return
	}

	httpx.RespondJSON(w, http.StatusCreated, responseFor(created))
}

func (h *handler) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := organizationIDFromContext(w, r)
	if !ok {
		return
	}

	variants, err := h.service.ListByProduct(r.Context(), orgID, chi.URLParam(r, "productID"))
	if err != nil {
		respondServiceError(w, err, "failed to list product variants")
		return
	}

	response := make([]VariantResponse, 0, len(variants))
	for _, v := range variants {
		response = append(response, responseFor(v))
	}
	httpx.RespondJSON(w, http.StatusOK, response)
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

	httpx.RespondJSON(w, http.StatusOK, responseFor(v))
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

	request, err := httpx.DecodeJSON[UpdateRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	updated, err := h.service.Update(r.Context(), domain.ProductVariant{
		ID:             chi.URLParam(r, "id"),
		OrganizationID: orgID,
		ProductID:      chi.URLParam(r, "productID"),
		Name:           request.Name,
		Price:          request.Price,
		Currency:       request.Currency,
		Stock:          request.Stock,
		SKU:            request.SKU,
		Status:         request.Status,
	}, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to update product variant")
		return
	}

	httpx.RespondJSON(w, http.StatusOK, responseFor(updated))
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
	case errors.Is(err, domain.ErrProductVariantSKUConflict), errors.Is(err, domain.ErrProductVariantNotSoftDeleted):
		httpx.RespondError(w, http.StatusConflict, "CONFLICT", err.Error())
	default:
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", fallbackMessage)
	}
}

func responseFor(v domain.ProductVariant) VariantResponse {
	return VariantResponse{
		ID:        v.ID,
		ProductID: v.ProductID,
		Name:      v.Name,
		Price:     v.Price,
		Currency:  v.Currency,
		Stock:     v.Stock,
		SKU:       v.SKU,
		Status:    v.Status,
		CreatedBy: v.CreatedBy,
	}
}
