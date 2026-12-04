package router

import (
	"net/http"

	"bearuang/internal/clock"
	"bearuang/internal/database"
	"bearuang/internal/middleware"
	"bearuang/internal/module/auth/authentication"
	"bearuang/internal/module/auth/session"
	"bearuang/internal/module/identity/principal"
	"bearuang/internal/module/identity/user"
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
		r.Group(func(r chi.Router) {
			r.Use(middleware.WithAuth(sessions.Service, clock))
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
