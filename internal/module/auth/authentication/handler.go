package authentication

import (
	"bearuang/internal/domain"
	"bearuang/pkg/httpx"
	"context"
	"net/http"
)

type Service interface {
	Login(ctx context.Context, email, password string) (domain.User, domain.Session, error)
	Register(ctx context.Context, user domain.User) (domain.User, domain.Session, error)
}

type handler struct {
	service Service
}

func NewHandler(service Service) *handler {
	return &handler{
		service: service,
	}
}

func (h *handler) Login(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[LoginRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, err.Error(), "BAD_REQUEST")
		return
	}

	user, session, err := h.service.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, err.Error(), "INTERNAL_SERVER_ERROR")
		return
	}

	cookie := &http.Cookie{
		Name:     "__Host-session",
		Value:    session.ID,
		Path:     "/",
		MaxAge:   30 * 24 * 60 * 60,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
	http.SetCookie(w, cookie)

	res := UserResponse{
		ID:          user.ID,
		DisplayName: user.DisplayName,
		Email:       user.Email,
	}
	httpx.RespondJSON(w, http.StatusOK, res)
}

func (h *handler) Register(w http.ResponseWriter, r *http.Request) {

}
