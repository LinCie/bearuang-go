package testutil

import (
	"net/http"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/category"
	"bearuang/internal/module/catalogue/product"
	"bearuang/internal/module/catalogue/variant"
	organizationcontext "bearuang/internal/organization"
	"bearuang/internal/principal"

	"github.com/go-chi/chi/v5"
)

func WithCatalogueContext(req *http.Request, orgID, userID string) *http.Request {
	ctx := req.Context()
	if orgID != "" {
		ctx = organizationcontext.WithContext(ctx, orgID)
	}
	if userID != "" {
		ctx = principal.WithContext(ctx, domain.Principal{ID: userID, Kind: domain.PrincipalKindUser})
	}
	return req.WithContext(ctx)
}

func NewCategoryRouter(service category.Service) http.Handler {
	h := category.NewHandler(service)
	r := chi.NewRouter()
	r.Post("/categories", h.Create)
	r.Get("/categories", h.List)
	r.Get("/categories/{categoryID}", h.Get)
	r.Patch("/categories/{categoryID}", h.Update)
	r.Delete("/categories/{categoryID}", h.Delete)
	return r
}

func NewProductRouter(service product.Service) http.Handler {
	h := product.NewHandler(service)
	r := chi.NewRouter()
	r.Post("/products", h.Create)
	r.Get("/products", h.List)
	r.Get("/products/{id}", h.Get)
	r.Patch("/products/{id}", h.Update)
	r.Delete("/products/{id}", h.Delete)
	r.Delete("/products/{id}/permanent", h.PermanentDelete)
	return r
}

func NewVariantRouter(service variant.Service) http.Handler {
	h := variant.NewHandler(service)
	r := chi.NewRouter()
	r.Post("/products/{productID}/variants", h.Create)
	r.Get("/products/{productID}/variants", h.List)
	r.Get("/products/{productID}/variants/{id}", h.Get)
	r.Patch("/products/{productID}/variants/{id}", h.Update)
	r.Delete("/products/{productID}/variants/{id}", h.Delete)
	r.Delete("/products/{productID}/variants/{id}/permanent", h.PermanentDelete)
	return r
}
