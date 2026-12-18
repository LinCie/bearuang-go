package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/middleware/mock"
	"bearuang/internal/principal"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func TestWithAuth(t *testing.T) {
	now := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	valid := domain.Session{
		ID:                "session-1",
		UserID:            "user-1",
		IdleExpiresAt:     now.Add(time.Hour),
		AbsoluteExpiresAt: now.Add(2 * time.Hour),
	}
	storageErr := errors.New("storage failed")

	tests := []struct {
		name       string
		noCookie   bool
		setupMock  func(mockService *mock.MockSessionService)
		wantStatus int
		wantClear  bool
	}{
		{
			name:       "missing cookie",
			noCookie:   true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "session not found",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(domain.Session{}, domain.ErrSessionNotFound)
			},
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "find failure",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(domain.Session{}, storageErr)
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "valid",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(valid, nil)
				mockService.EXPECT().UpdateIdle(gomock.Any(), valid.ID).Return(domain.Session{}, nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name: "idle expiry just after now",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withExpiry(valid, now.Add(time.Nanosecond), valid.AbsoluteExpiresAt), nil)
				mockService.EXPECT().UpdateIdle(gomock.Any(), valid.ID).Return(domain.Session{}, nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name: "idle expiry at now",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withExpiry(valid, now, valid.AbsoluteExpiresAt), nil)
			},
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name: "idle expiry before now",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withExpiry(valid, now.Add(-time.Nanosecond), valid.AbsoluteExpiresAt), nil)
			},
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name: "absolute expiry just after now",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withExpiry(valid, valid.IdleExpiresAt, now.Add(time.Nanosecond)), nil)
				mockService.EXPECT().UpdateIdle(gomock.Any(), valid.ID).Return(domain.Session{}, nil)
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name: "absolute expiry at now",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withExpiry(valid, valid.IdleExpiresAt, now), nil)
				mockService.EXPECT().Revoke(gomock.Any(), valid.ID).Return(nil)
			},
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name: "absolute expiry before now",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withExpiry(valid, valid.IdleExpiresAt, now.Add(-time.Nanosecond)), nil)
				mockService.EXPECT().Revoke(gomock.Any(), valid.ID).Return(nil)
			},
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name: "revoked",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withRevoked(valid, now), nil)
			},
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name: "revoked and absolute expired",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withRevoked(withExpiry(valid, valid.IdleExpiresAt, now), now), nil)
			},
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name: "revoke failure",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(withExpiry(valid, valid.IdleExpiresAt, now), nil)
				mockService.EXPECT().Revoke(gomock.Any(), valid.ID).Return(storageErr)
			},
			wantStatus: http.StatusInternalServerError,
			wantClear:  true,
		},
		{
			name: "update not found",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(valid, nil)
				mockService.EXPECT().UpdateIdle(gomock.Any(), valid.ID).Return(domain.Session{}, domain.ErrSessionNotFound)
			},
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name: "update failure",
			setupMock: func(mockService *mock.MockSessionService) {
				mockService.EXPECT().FindByToken(gomock.Any(), "token").Return(valid, nil)
				mockService.EXPECT().UpdateIdle(gomock.Any(), valid.ID).Return(domain.Session{}, storageErr)
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockService := mock.NewMockSessionService(gomock.NewController(t))
			if tc.setupMock != nil {
				tc.setupMock(mockService)
			}

			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				authenticatedPrincipal, ok := principal.FromContext(r.Context())
				require.True(t, ok)
				require.Equal(t, domain.Principal{ID: valid.UserID, Kind: domain.PrincipalKindUser}, authenticatedPrincipal)
				w.WriteHeader(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if !tc.noCookie {
				req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "token"})
			}
			response := httptest.NewRecorder()
			// When
			WithAuth(mockService, fixedClock{now})(next).ServeHTTP(response, req)

			// Then
			require.Equal(t, tc.wantStatus, response.Code)
			require.Equal(t, tc.wantStatus == http.StatusNoContent, called)
			cookies := response.Result().Cookies()
			if tc.wantClear {
				require.Len(t, cookies, 1)
				require.Equal(t, "__Host-session", cookies[0].Name)
				require.Equal(t, -1, cookies[0].MaxAge)
			} else {
				require.Empty(t, cookies)
			}
		})
	}
}

func withExpiry(s domain.Session, idle, absolute time.Time) domain.Session {
	s.IdleExpiresAt = idle
	s.AbsoluteExpiresAt = absolute
	return s
}

func withRevoked(s domain.Session, now time.Time) domain.Session {
	s.RevokedAt = &now
	return s
}
