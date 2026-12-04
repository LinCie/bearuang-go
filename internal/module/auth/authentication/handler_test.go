package authentication

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/auth/authentication/mock"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Login(t *testing.T) {
	user := domain.User{ID: "user-1", DisplayName: "User", Email: "user@example.com", PasswordHash: "secret-hash"}
	failure := errors.New("service failure")
	for _, tt := range []struct {
		name   string
		body   string
		call   bool
		err    error
		status int
		code   string
	}{
		{name: "logs in", body: `{"email":"user@example.com","password":"password"}`, call: true, status: http.StatusOK},
		{name: "malformed json", body: `{`, status: http.StatusBadRequest, code: "BAD_REQUEST"},
		{name: "invalid request", body: `{"email":"invalid","password":""}`, status: http.StatusBadRequest, code: "BAD_REQUEST"},
		{name: "invalid credentials", body: `{"email":"user@example.com","password":"password"}`, call: true, err: fmt.Errorf("login: %w", ErrInvalidCredentials), status: http.StatusUnauthorized, code: "INVALID_CREDENTIALS"},
		{name: "service failure", body: `{"email":"user@example.com","password":"password"}`, call: true, err: failure, status: http.StatusInternalServerError, code: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(tt.body))
			if tt.call {
				service.EXPECT().Login(req.Context(), user.Email, "password").Return(user, domain.Session{}, "token", tt.err)
			}
			w := httptest.NewRecorder()
			NewHandler(service).Login(w, req)
			require.Equal(t, tt.status, w.Code)
			require.Equal(t, "application/json", w.Header().Get("Content-Type"))
			if tt.status == http.StatusOK {
				require.JSONEq(t, `{"data":{"id":"user-1","display_name":"User","email":"user@example.com"}}`, w.Body.String())
				require.Equal(t, []*http.Cookie{{Name: "__Host-session", Value: "token", Path: "/", MaxAge: 2592000, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, Raw: "__Host-session=token; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Lax"}}, w.Result().Cookies())
			} else {
				require.Contains(t, w.Body.String(), `"code":"`+tt.code+`"`)
				require.Empty(t, w.Result().Cookies())
			}
		})
	}
}

func TestHandler_Register(t *testing.T) {
	input := domain.User{DisplayName: "User", Email: "user@example.com"}
	user := input
	user.ID = "user-1"
	user.PasswordHash = "secret-hash"
	failure := errors.New("service failure")
	for _, tt := range []struct {
		name   string
		body   string
		call   bool
		err    error
		status int
		code   string
	}{
		{name: "registers a user", body: `{"display_name":"User","email":"user@example.com","password":"password"}`, call: true, status: http.StatusOK},
		{name: "malformed json", body: `{`, status: http.StatusBadRequest, code: "BAD_REQUEST"},
		{name: "invalid request", body: `{"display_name":"","email":"invalid","password":""}`, status: http.StatusBadRequest, code: "BAD_REQUEST"},
		{name: "service failure", body: `{"display_name":"User","email":"user@example.com","password":"password"}`, call: true, err: failure, status: http.StatusInternalServerError, code: "INTERNAL_SERVER_ERROR"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(tt.body))
			if tt.call {
				service.EXPECT().Register(req.Context(), input, "password").Return(user, domain.Session{}, "token", tt.err)
			}
			w := httptest.NewRecorder()
			NewHandler(service).Register(w, req)
			require.Equal(t, tt.status, w.Code)
			require.Equal(t, "application/json", w.Header().Get("Content-Type"))
			if tt.status == http.StatusOK {
				require.JSONEq(t, `{"data":{"id":"user-1","display_name":"User","email":"user@example.com"}}`, w.Body.String())
				require.Equal(t, []*http.Cookie{{Name: "__Host-session", Value: "token", Path: "/", MaxAge: 2592000, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, Raw: "__Host-session=token; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Lax"}}, w.Result().Cookies())
			} else {
				require.Contains(t, w.Body.String(), `"code":"`+tt.code+`"`)
				require.Empty(t, w.Result().Cookies())
			}
		})
	}
}
