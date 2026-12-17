package middleware

import (
	"context"
	"errors"
	"net/http"

	"bearuang/internal/platform/clock"
	"bearuang/internal/domain"
	"bearuang/internal/principal"
	"bearuang/internal/platform/httpx"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=auth.go -destination=mock/session.go -package=mock -mock_names=sessionService=MockSessionService

type sessionService interface {
	FindByToken(ctx context.Context, token string) (domain.Session, error)
	UpdateIdle(ctx context.Context, id string) (domain.Session, error)
	Revoke(ctx context.Context, id string) error
}

func WithAuth(service sessionService, clock clock.Clock) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			token, err := r.Cookie("__Host-session")
			if err != nil {
				httpx.RespondError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
				return
			}

			session, err := service.FindByToken(ctx, token.Value)
			if err != nil {
				if errors.Is(err, domain.ErrSessionNotFound) {
					httpx.RespondError(w, http.StatusUnauthorized, "INVALID_SESSION", "invalid session")
					return
				}

				httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to retrieve session")
				return
			}

			now := clock.Now()
			if !session.IsRevoked() && !now.Before(session.AbsoluteExpiresAt) {
				if err := service.Revoke(ctx, session.ID); err != nil {
					httpx.RevokeSessionCookie(w)
					httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to revoke session")
					return
				}
			}

			if !session.IsValid(now) {
				httpx.RevokeSessionCookie(w)
				httpx.RespondError(w, http.StatusUnauthorized, "INVALID_SESSION", "session expired or revoked")
				return
			}

			_, err = service.UpdateIdle(ctx, session.ID)
			if err != nil {
				if errors.Is(err, domain.ErrSessionNotFound) {
					httpx.RevokeSessionCookie(w)
					httpx.RespondError(w, http.StatusUnauthorized, "INVALID_SESSION", "invalid session")
					return
				}

				httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", "failed to update session")
				return
			}

			ctx = principal.WithContext(ctx, domain.Principal{ID: session.UserID, Kind: domain.PrincipalKindUser})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
