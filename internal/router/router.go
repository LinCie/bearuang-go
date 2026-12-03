package router

import (
	"net/http"

	"bearuang/internal/middleware"
	"bearuang/internal/module/auth/authentication"
	"bearuang/internal/module/auth/session"
	"bearuang/internal/module/identity/user"
	"bearuang/pkg/argon2id"

	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"
)

func NewRouter(db *sqlx.DB) http.Handler {
	users := user.NewModule(db)
	sessions := session.NewModule(db)
	auth := authentication.NewModule(users.Service, &argon2id.Argon2IDHasher{}, sessions.Service)

	r := chi.NewRouter()
	r.Route("/v1", func(r chi.Router) {
		r.Route("/auth", func(r chi.Router) {
			r.Post("/login", auth.Handler.Login)
			r.Post("/register", auth.Handler.Register)
		})
		r.Group(func(r chi.Router) {
			r.Use(middleware.WithAuth(sessions.Service))
		})
	})

	return r
}
