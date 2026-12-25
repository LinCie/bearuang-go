package stock

import (
	"context"
	"errors"
	"net/http"

	"bearuang/internal/domain"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
)

var validateFilter = validator.New()

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=handler.go -destination=mock/service.go -package=mock
type Service interface {
	ListWarehouseStocks(context.Context, string, string, pagination.Params) (pagination.Result[WarehouseStockItem], error)
	ListVariantStocks(context.Context, string, string, string, pagination.Params) (pagination.Result[VariantStockItem], error)
	ListMovements(context.Context, string, MovementFilter, pagination.Params) (pagination.Result[domain.StockMovement], error)
	FindMovement(context.Context, string, string) (domain.StockMovement, error)
	CreateMovement(context.Context, domain.StockMovement) (domain.StockMovement, error)
}

type handler struct{ service Service }

func NewHandler(service Service) *handler { return &handler{service: service} }

func (h *handler) CreateMovement(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}
	currentPrincipal, ok := httpx.AuthenticatedPrincipal(w, r)
	if !ok {
		return
	}

	request, err := httpx.DecodeJSON[CreateStockMovementRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	movement := request.ToDomain()
	if err := validateCost(movement); err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid unit_cost for movement type")
		return
	}
	reason, err := normalizeAdjustmentReason(movement.Type, movement.Reason)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "reason is required for adjustments")
		return
	}
	movement.Reason = reason

	movement.OrganizationID = organizationID
	movement.CreatedBy = currentPrincipal.ID

	created, err := h.service.CreateMovement(r.Context(), movement)
	if err != nil {
		respondServiceError(w, err, "failed to create stock movement")
		return
	}

	httpx.RespondData(w, http.StatusCreated, ToResponse(created))
}

func (h *handler) ListWarehouseStocks(w http.ResponseWriter, r *http.Request) {
	warehouseID := chi.URLParam(r, "id")
	organizationID, params, ok := balanceParams(w, r, warehouseID)
	if !ok {
		return
	}
	page, err := h.service.ListWarehouseStocks(r.Context(), organizationID, warehouseID, params)
	if err != nil {
		respondServiceError(w, err, "failed to list warehouse stocks")
		return
	}
	if page.Data == nil {
		page.Data = []WarehouseStockItem{}
	}
	httpx.RespondDataWithPagination(w, page.Data, pagination.Metadata{Limit: params.Limit, Offset: params.Offset, Total: page.Total})
}

func (h *handler) ListVariantStocks(w http.ResponseWriter, r *http.Request) {
	productID, variantID := chi.URLParam(r, "productID"), chi.URLParam(r, "id")
	organizationID, params, ok := balanceParams(w, r, productID, variantID)
	if !ok {
		return
	}
	page, err := h.service.ListVariantStocks(r.Context(), organizationID, productID, variantID, params)
	if err != nil {
		respondServiceError(w, err, "failed to list variant stocks")
		return
	}
	if page.Data == nil {
		page.Data = []VariantStockItem{}
	}
	httpx.RespondDataWithPagination(w, page.Data, pagination.Metadata{Limit: params.Limit, Offset: params.Offset, Total: page.Total})
}

func balanceParams(w http.ResponseWriter, r *http.Request, ids ...string) (string, pagination.Params, bool) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return "", pagination.Params{}, false
	}
	for _, id := range ids {
		if err := validateFilter.Var(id, "uuid_rfc4122"); err != nil {
			httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid stock resource ID")
			return "", pagination.Params{}, false
		}
	}
	params, err := pagination.Parse(r.URL.Query())
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return "", pagination.Params{}, false
	}
	if params.Search != "" {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "search is not supported for stock balances")
		return "", pagination.Params{}, false
	}
	return organizationID, params, true
}

func (h *handler) ListMovements(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	params, err := pagination.Parse(query)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}
	if params.Search != "" {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "search is not supported for stock movements")
		return
	}
	filter := MovementFilter{
		WarehouseID: query.Get("warehouse_id"),
		VariantID:   query.Get("variant_id"),
		Type:        domain.StockMovementType(query.Get("type")),
	}
	if err := validateFilter.Struct(filter); err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "invalid stock movement filter")
		return
	}

	page, err := h.service.ListMovements(r.Context(), organizationID, filter, params)
	if err != nil {
		respondServiceError(w, err, "failed to list stock movements")
		return
	}
	response := make([]StockMovementResponse, 0, len(page.Data))
	for _, movement := range page.Data {
		response = append(response, ToResponse(movement))
	}
	metadata := pagination.Metadata{Limit: params.Limit, Offset: params.Offset, Total: page.Total}
	httpx.RespondDataWithPagination(w, response, metadata)
}

func (h *handler) GetMovement(w http.ResponseWriter, r *http.Request) {
	organizationID, ok := httpx.OrganizationIDFromContext(w, r)
	if !ok {
		return
	}
	movement, err := h.service.FindMovement(r.Context(), organizationID, chi.URLParam(r, "id"))
	if err != nil {
		respondServiceError(w, err, "failed to retrieve stock movement")
		return
	}
	httpx.RespondData(w, http.StatusOK, ToResponse(movement))
}

func respondServiceError(w http.ResponseWriter, err error, fallbackMessage string) {
	switch {
	case errors.Is(err, domain.ErrStockInvalidInput):
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
	case errors.Is(err, domain.ErrStockMovementNotFound), errors.Is(err, domain.ErrWarehouseNotFound), errors.Is(err, domain.ErrProductVariantNotFound):
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
	case errors.Is(err, domain.ErrInsufficientStock), errors.Is(err, domain.ErrStockCapacityExceeded):
		httpx.RespondError(w, http.StatusConflict, "CONFLICT", err.Error())
	default:
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", fallbackMessage)
	}
}
