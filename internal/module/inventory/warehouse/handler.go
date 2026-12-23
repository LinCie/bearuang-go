package warehouse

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
	Create(ctx context.Context, warehouse domain.Warehouse, actorID string) (domain.Warehouse, error)
	List(ctx context.Context, organizationID string, params pagination.Params) (pagination.Result[domain.Warehouse], error)
	Find(ctx context.Context, organizationID, warehouseID string) (domain.Warehouse, error)
	Update(ctx context.Context, warehouse domain.Warehouse, actorID string) (domain.Warehouse, error)
	SoftDelete(ctx context.Context, organizationID, warehouseID, actorID string) error
	PermanentDelete(ctx context.Context, organizationID, warehouseID, actorID string) error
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

	request, err := httpx.DecodeJSON[CreateWarehouseRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	warehouse := request.ToDomain()
	warehouse.OrganizationID = organizationID
	created, err := h.service.Create(r.Context(), warehouse, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to create warehouse")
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
		respondServiceError(w, err, "failed to list warehouses")
		return
	}

	response := make([]WarehouseResponse, 0, len(page.Data))
	for _, warehouse := range page.Data {
		response = append(response, ToResponse(warehouse))
	}
	metadata := pagination.Metadata{Limit: params.Limit, Offset: params.Offset, Total: page.Total}
	httpx.RespondDataWithPagination(w, response, metadata)
}

func (h *handler) Get(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}

	warehouse, err := h.service.Find(r.Context(), organizationID, chi.URLParam(r, "id"))
	if err != nil {
		respondServiceError(w, err, "failed to retrieve warehouse")
		return
	}

	httpx.RespondData(w, http.StatusOK, ToResponse(warehouse))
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

	request, err := httpx.DecodeJSON[UpdateWarehouseRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	warehouse := request.ToDomain()
	warehouse.ID = chi.URLParam(r, "id")
	warehouse.OrganizationID = organizationID
	updated, err := h.service.Update(r.Context(), warehouse, currentPrincipal.ID)
	if err != nil {
		respondServiceError(w, err, "failed to update warehouse")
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

	if err := h.service.SoftDelete(r.Context(), organizationID, chi.URLParam(r, "id"), currentPrincipal.ID); err != nil {
		respondServiceError(w, err, "failed to delete warehouse")
		return
	}

	httpx.RespondNoContent(w)
}

func (h *handler) PermanentDelete(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := httpx.AuthenticatedPrincipal(w, r)
	if !ok {
		return
	}

	if err := h.service.PermanentDelete(r.Context(), organizationID, chi.URLParam(r, "id"), currentPrincipal.ID); err != nil {
		respondServiceError(w, err, "failed to permanently delete warehouse")
		return
	}

	httpx.RespondNoContent(w)
}

func respondServiceError(w http.ResponseWriter, err error, fallbackMessage string) {
	switch {
	case errors.Is(err, domain.ErrWarehouseNotFound):
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrWarehouseNotSoftDeleted), errors.Is(err, domain.ErrStockConflict):
		httpx.RespondError(w, http.StatusConflict, "CONFLICT", err.Error())
	case errors.Is(err, domain.ErrWarehouseInvalidInput), errors.Is(err, domain.ErrWarehouseInvalidID):
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
	default:
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", fallbackMessage)
	}
}
