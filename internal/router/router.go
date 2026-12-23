package router

import (
	"net/http"

	"bearuang/internal/middleware"
	"bearuang/internal/module/audit/auditlog"
	"bearuang/internal/module/auth/authentication"
	"bearuang/internal/module/auth/session"
	"bearuang/internal/module/catalogue/category"
	"bearuang/internal/module/catalogue/product"
	"bearuang/internal/module/catalogue/variant"
	"bearuang/internal/module/identity/principal"
	"bearuang/internal/module/identity/user"
	"bearuang/internal/module/inventory/stock"
	"bearuang/internal/module/inventory/warehouse"
	"bearuang/internal/module/organization/member"
	"bearuang/internal/module/organization/organization"
	"bearuang/internal/platform/argon2id"
	"bearuang/internal/platform/clock"
	"bearuang/internal/platform/database"
	"bearuang/internal/platform/httpx"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/jmoiron/sqlx"
)

func NewRouter(db *sqlx.DB) http.Handler {
	transactions := database.NewTransactionManager(db)
	systemClock := clock.Real{}

	principals := principal.NewModule(db)
	users := user.NewModule(db, transactions, principals.Service)
	sessions := session.NewModule(db, systemClock)
	auth := authentication.NewModule(&argon2id.Argon2IDHasher{}, users.Service, sessions.Service)

	members := member.NewModule(db)
	organizations := organization.NewModule(db, transactions, members.Service)

	auditLogs := auditlog.NewModule(db)
	variants := variant.NewModule(db, transactions, auditLogs.Service)
	products := product.NewModule(db, transactions, variants.Service, auditLogs.Service)
	categories := category.NewModule(db, transactions, auditLogs.Service)
	stocks := stock.NewModule(db, transactions, auditLogs.Service)
	warehouses := warehouse.NewModule(db, transactions, auditLogs.Service)

	r := chi.NewRouter()

	r.Use(
		chimiddleware.Logger,
		chimiddleware.Recoverer,
		middleware.WithSecurityHeaders,
		chimiddleware.StripSlashes,
		middleware.WithMaxBody,
	)

	r.Route("/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.Post("/login", auth.Handler.Login)
			r.Post("/register", auth.Handler.Register)
		})
		r.Group(func(r chi.Router) {
			r.Use(middleware.WithAuth(sessions.Service, systemClock))

			r.Route("/organizations", func(r chi.Router) {
				r.Post("/", organizations.Handler.Create)
				r.Get("/", organizations.Handler.List)

				r.Route("/{id}", func(r chi.Router) {
					r.Get("/", organizations.Handler.Get)
					r.Patch("/", organizations.Handler.Update)
					r.Delete("/", organizations.Handler.Delete)
				})
			})

			r.Group(func(r chi.Router) {
				r.Use(middleware.WithOrganization(members.Service))

				r.Route("/categories", func(r chi.Router) {
					r.Post("/", categories.Handler.Create)
					r.Get("/", categories.Handler.List)
					r.Route("/{categoryID}", func(r chi.Router) {
						r.Get("/", categories.Handler.Get)
						r.Patch("/", categories.Handler.Update)
						r.Delete("/", categories.Handler.Delete)
					})
				})

				r.Route("/products", func(r chi.Router) {
					r.Post("/", products.Handler.Create)
					r.Get("/", products.Handler.List)

					r.Route("/{id}", func(r chi.Router) {
						r.Get("/", products.Handler.Get)
						r.Patch("/", products.Handler.Update)
						r.Delete("/", products.Handler.Delete)
						r.Delete("/permanent", products.Handler.PermanentDelete)
					})

					r.Route("/{productID}/variants", func(r chi.Router) {
						r.Post("/", variants.Handler.Create)
						r.Get("/", variants.Handler.List)
						r.Route("/{id}", func(r chi.Router) {
							r.Get("/", variants.Handler.Get)
							r.Get("/stocks", stocks.Handler.ListVariantStocks)
							r.Patch("/", variants.Handler.Update)
							r.Delete("/", variants.Handler.Delete)
							r.Delete("/permanent", variants.Handler.PermanentDelete)
						})
					})
				})

				r.Route("/stock-movements", func(r chi.Router) {
					r.Post("/", stocks.Handler.CreateMovement)
					r.Get("/", stocks.Handler.ListMovements)
					r.Get("/{id}", stocks.Handler.GetMovement)
				})

				r.Route("/warehouses", func(r chi.Router) {
					r.Post("/", warehouses.Handler.Create)
					r.Get("/", warehouses.Handler.List)
					r.Route("/{id}", func(r chi.Router) {
						r.Get("/", warehouses.Handler.Get)
						r.Get("/stocks", stocks.Handler.ListWarehouseStocks)
						r.Patch("/", warehouses.Handler.Update)
						r.Delete("/", warehouses.Handler.Delete)
						r.Delete("/permanent", warehouses.Handler.PermanentDelete)
					})
				})
			})
		})
	})

	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.RespondError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.RespondError(w, http.StatusNotFound, "NOT_FOUND", "route not found")
	})

	return r
}
