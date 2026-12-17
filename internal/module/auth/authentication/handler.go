package authentication

import (
	"bearuang/internal/domain"
	"bearuang/internal/platform/httpx"
	"context"
	"errors"
	"net/http"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=handler.go -destination=mock/service.go -package=mock -mock_names=Service=MockService

type Service interface {
	Login(ctx context.Context, email, password string) (domain.User, domain.Session, string, error)
	Register(ctx context.Context, user domain.User, password string) (domain.User, domain.Session, string, error)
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
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	user, _, token, err := h.service.Login(r.Context(), req.Email, req.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		httpx.RespondError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid credentials")
		return
	}
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", err.Error())
		return
	}

	httpx.SetSessionCookie(w, token)

	res := UserResponse{
		ID:          user.ID,
		DisplayName: user.DisplayName,
		Email:       user.Email,
	}
	httpx.RespondJSON(w, http.StatusOK, res)
}

func (h *handler) Register(w http.ResponseWriter, r *http.Request) {
	req, err := httpx.DecodeJSON[RegisterRequest](r.Body)
	if err != nil {
		httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	user := domain.User{
		DisplayName: req.DisplayName,
		Email:       req.Email,
	}
	user, _, token, err := h.service.Register(r.Context(), user, req.Password)
	if err != nil {
		httpx.RespondError(w, http.StatusInternalServerError, "INTERNAL_SERVER_ERROR", err.Error())
		return
	}

	httpx.SetSessionCookie(w, token)

	res := UserResponse{
		ID:          user.ID,
		DisplayName: user.DisplayName,
		Email:       user.Email,
	}
	httpx.RespondJSON(w, http.StatusOK, res)
}
