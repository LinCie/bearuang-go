package testutil

import (
	"net/http"

	"bearuang/internal/module/inventory/warehouse"

	"github.com/go-chi/chi/v5"
)

func NewWarehouseRouter(service warehouse.Service) http.Handler {
	h := warehouse.NewHandler(service)
	r := chi.NewRouter()
	r.Post("/warehouses", h.Create)
	r.Get("/warehouses", h.List)
	r.Get("/warehouses/{id}", h.Get)
	r.Patch("/warehouses/{id}", h.Update)
	r.Delete("/warehouses/{id}", h.Delete)
	r.Delete("/warehouses/{id}/permanent", h.PermanentDelete)
	return r
}
