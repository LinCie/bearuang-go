package router

import (
	"net/http"

	"bearuang/internal/clock"
	"bearuang/internal/database"
	"bearuang/internal/middleware"
	"bearuang/internal/module/audit/auditlog"
	"bearuang/internal/module/auth/authentication"
	"bearuang/internal/module/auth/session"
	"bearuang/internal/module/catalogue/product"
	"bearuang/internal/module/catalogue/variant"
	"bearuang/internal/module/identity/principal"
	"bearuang/internal/module/identity/user"
	"bearuang/internal/module/organization/member"
	"bearuang/internal/module/organization/organization"
	"bearuang/pkg/argon2id"
	"bearuang/pkg/httpx"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/jmoiron/sqlx"
)

func NewRouter(db *sqlx.DB) http.Handler {
	transactions := database.NewTransactionManager(db)
	principals := principal.NewModule(db)
	users := user.NewModule(db, principals.Service, transactions)
	clock := clock.Real{}
	sessions := session.NewModule(db, clock)
	auth := authentication.NewModule(users.Service, &argon2id.Argon2IDHasher{}, sessions.Service)
	members := member.NewModule(db)
	organizations := organization.NewModule(db, members.Service, transactions)
	auditLogs := auditlog.NewModule(db)
	variants := variant.NewModule(db, transactions, auditLogs.Service)
	products := product.NewModule(db, variants.Service, transactions, auditLogs.Service)

	r := chi.NewRouter()

	r.Use(
		chimiddleware.Recoverer,
		chimiddleware.CleanPath,
		chimiddleware.StripSlashes,
		chimiddleware.Logger,
		middleware.WithSecurityHeaders,
		middleware.WithMaxBody,
	)

	r.Route("/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.Post("/login", auth.Handler.Login)
			r.Post("/register", auth.Handler.Register)
		})
		r.Group(func(authenticated chi.Router) {
			authenticated.Use(middleware.WithAuth(sessions.Service, clock))

			authenticated.Group(func(r chi.Router) {
				r.Post("/organizations", organizations.Handler.Create)
				r.Get("/organizations", organizations.Handler.List)
				r.Get("/organizations/{id}", organizations.Handler.Get)
				r.Patch("/organizations/{id}", organizations.Handler.Update)
				r.Delete("/organizations/{id}", organizations.Handler.Delete)
			})

			authenticated.Group(func(r chi.Router) {
				r.Use(middleware.WithOrganization(members.Service))

				r.Post("/products", products.Handler.Create)
				r.Get("/products", products.Handler.List)
				r.Get("/products/{id}", products.Handler.Get)
				r.Patch("/products/{id}", products.Handler.Update)
				r.Delete("/products/{id}", products.Handler.Delete)
				r.Delete("/products/{id}/permanent", products.Handler.PermanentDelete)

				r.Post("/products/{productID}/variants", variants.Handler.Create)
				r.Get("/products/{productID}/variants", variants.Handler.List)
				r.Get("/products/{productID}/variants/{id}", variants.Handler.Get)
				r.Patch("/products/{productID}/variants/{id}", variants.Handler.Update)
				r.Delete("/products/{productID}/variants/{id}", variants.Handler.Delete)
				r.Delete("/products/{productID}/variants/{id}/permanent", variants.Handler.PermanentDelete)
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
