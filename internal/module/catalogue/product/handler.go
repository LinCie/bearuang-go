package product

import (
	"context"
	"errors"
	"net/http"

	"bearuang/internal/domain"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/pagination"
	"bearuang/internal/principal"
	"bearuang/internal/platform/httpx"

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

	request, err := httpx.DecodeJSON[CreateRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	var variants []domain.ProductVariant
	if len(request.Variants) > 0 {
		variants = make([]domain.ProductVariant, 0, len(request.Variants))
		for _, v := range request.Variants {
			variants = append(variants, domain.ProductVariant{
				Name:        v.Name,
				Description: v.Description,
				Price:       v.Price,
				Currency:    v.Currency,
				Stock:       v.Stock,
				SKU:         v.SKU,
				Status:      v.Status,
			})
		}
	}

	created, err := h.service.Create(r.Context(), domain.Product{
		OrganizationID: orgID,
		Name:           request.Name,
		Description:    request.Description,
		Status:         request.Status,
		CreatedBy:      currentPrincipal.ID,
	}, variants)
	if err != nil {
		respondServiceError(w, err, "failed to create product")
		return
	}

	httpx.RespondJSON(w, http.StatusCreated, responseFor(created))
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
		response = append(response, responseFor(p))
	}
	httpx.RespondPaginated(w, response, httpx.Pagination{Limit: params.Limit, Offset: params.Offset, Total: page.Total})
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

	httpx.RespondJSON(w, http.StatusOK, responseFor(p))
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

	updated, err := h.service.Update(r.Context(), domain.Product{
		ID:             chi.URLParam(r, "id"),
		OrganizationID: orgID,
		Name:           request.Name,
		Description:    request.Description,
		Status:         request.Status,
	}, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to update product")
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

func responseFor(p domain.Product) ProductResponse {
	var variants []VariantResponse
	if len(p.Variants) > 0 {
		variants = make([]VariantResponse, 0, len(p.Variants))
		for _, v := range p.Variants {
			variants = append(variants, VariantResponse{
				ID:          v.ID,
				ProductID:   v.ProductID,
				Name:        v.Name,
				Description: v.Description,
				Price:       v.Price,
				Currency:    v.Currency,
				Stock:       v.Stock,
				SKU:         v.SKU,
				Status:      v.Status,
				CreatedBy:   v.CreatedBy,
			})
		}
	}
	return ProductResponse{
		ID:             p.ID,
		OrganizationID: p.OrganizationID,
		Name:           p.Name,
		Description:    p.Description,
		Status:         p.Status,
		CreatedBy:      p.CreatedBy,
		Variants:       variants,
	}
}
