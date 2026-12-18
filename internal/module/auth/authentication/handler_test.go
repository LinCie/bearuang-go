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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestHandler_Login(t *testing.T) {
	user := domain.User{ID: "user-1", DisplayName: "User", Email: "user@example.com", PasswordHash: "secret-hash"}
	failure := errors.New("service failure")

	tests := []struct {
		name       string
		body       string
		setupMock  func(mockService *mock.MockService, req *http.Request)
		wantStatus int
		wantCode   string
	}{
		{
			name: "logs in",
			body: `{"email":"user@example.com","password":"password"}`,
			setupMock: func(mockService *mock.MockService, req *http.Request) {
				mockService.EXPECT().Login(req.Context(), user.Email, "password").Return(user, domain.Session{}, "token", nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "malformed json",
			body:       `{`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid request",
			body:       `{"email":"invalid","password":""}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name: "invalid credentials",
			body: `{"email":"user@example.com","password":"password"}`,
			setupMock: func(mockService *mock.MockService, req *http.Request) {
				mockService.EXPECT().Login(req.Context(), user.Email, "password").Return(user, domain.Session{}, "token", fmt.Errorf("login: %w", ErrInvalidCredentials))
			},
			wantStatus: http.StatusUnauthorized,
			wantCode:   "INVALID_CREDENTIALS",
		},
		{
			name: "service failure",
			body: `{"email":"user@example.com","password":"password"}`,
			setupMock: func(mockService *mock.MockService, req *http.Request) {
				mockService.EXPECT().Login(req.Context(), user.Email, "password").Return(user, domain.Session{}, "token", failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(tc.body))
			if tc.setupMock != nil {
				tc.setupMock(mockService, req)
			}
			w := httptest.NewRecorder()

			// When
			NewHandler(mockService).Login(w, req)

			// Then
			require.Equal(t, tc.wantStatus, w.Code)
			require.Equal(t, "application/json", w.Header().Get("Content-Type"))
			if tc.wantStatus == http.StatusOK {
				assert.JSONEq(t, `{"data":{"id":"user-1","display_name":"User","email":"user@example.com"}}`, w.Body.String())
				require.Equal(t, []*http.Cookie{{Name: "__Host-session", Value: "token", Path: "/", MaxAge: 2592000, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, Raw: "__Host-session=token; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Lax"}}, w.Result().Cookies())
			} else {
				assert.Contains(t, w.Body.String(), `"code":"`+tc.wantCode+`"`)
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

	tests := []struct {
		name       string
		body       string
		setupMock  func(mockService *mock.MockService, req *http.Request)
		wantStatus int
		wantCode   string
	}{
		{
			name: "registers a user",
			body: `{"display_name":"User","email":"user@example.com","password":"password"}`,
			setupMock: func(mockService *mock.MockService, req *http.Request) {
				mockService.EXPECT().Register(req.Context(), input, "password").Return(user, domain.Session{}, "token", nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "malformed json",
			body:       `{`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "invalid request",
			body:       `{"display_name":"","email":"invalid","password":""}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name: "service failure",
			body: `{"display_name":"User","email":"user@example.com","password":"password"}`,
			setupMock: func(mockService *mock.MockService, req *http.Request) {
				mockService.EXPECT().Register(req.Context(), input, "password").Return(user, domain.Session{}, "token", failure)
			},
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL_SERVER_ERROR",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockService(gomock.NewController(t))
			req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(tc.body))
			if tc.setupMock != nil {
				tc.setupMock(mockService, req)
			}
			w := httptest.NewRecorder()

			// When
			NewHandler(mockService).Register(w, req)

			// Then
			require.Equal(t, tc.wantStatus, w.Code)
			require.Equal(t, "application/json", w.Header().Get("Content-Type"))
			if tc.wantStatus == http.StatusOK {
				assert.JSONEq(t, `{"data":{"id":"user-1","display_name":"User","email":"user@example.com"}}`, w.Body.String())
				require.Equal(t, []*http.Cookie{{Name: "__Host-session", Value: "token", Path: "/", MaxAge: 2592000, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode, Raw: "__Host-session=token; Path=/; Max-Age=2592000; HttpOnly; Secure; SameSite=Lax"}}, w.Result().Cookies())
			} else {
				assert.Contains(t, w.Body.String(), `"code":"`+tc.wantCode+`"`)
				require.Empty(t, w.Result().Cookies())
			}
		})
	}
}
