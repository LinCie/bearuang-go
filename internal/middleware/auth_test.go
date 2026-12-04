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

	for _, tt := range []struct {
		name       string
		noCookie   bool
		session    domain.Session
		findErr    error
		wantUpdate bool
		updateErr  error
		wantRevoke bool
		revokeErr  error
		wantStatus int
		wantClear  bool
	}{
		{
			name:       "missing cookie",
			noCookie:   true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "session not found",
			findErr:    domain.ErrSessionNotFound,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "find failure",
			findErr:    storageErr,
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:       "valid",
			session:    valid,
			wantUpdate: true,
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "idle expiry just after now",
			session:    withExpiry(valid, now.Add(time.Nanosecond), valid.AbsoluteExpiresAt),
			wantUpdate: true,
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "idle expiry at now",
			session:    withExpiry(valid, now, valid.AbsoluteExpiresAt),
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name:       "idle expiry before now",
			session:    withExpiry(valid, now.Add(-time.Nanosecond), valid.AbsoluteExpiresAt),
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name:       "absolute expiry just after now",
			session:    withExpiry(valid, valid.IdleExpiresAt, now.Add(time.Nanosecond)),
			wantUpdate: true,
			wantStatus: http.StatusNoContent,
		},
		{
			name:       "absolute expiry at now",
			session:    withExpiry(valid, valid.IdleExpiresAt, now),
			wantRevoke: true,
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name:       "absolute expiry before now",
			session:    withExpiry(valid, valid.IdleExpiresAt, now.Add(-time.Nanosecond)),
			wantRevoke: true,
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name:       "revoked",
			session:    withRevoked(valid, now),
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name:       "revoked and absolute expired",
			session:    withRevoked(withExpiry(valid, valid.IdleExpiresAt, now), now),
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name:       "revoke failure",
			session:    withExpiry(valid, valid.IdleExpiresAt, now),
			wantRevoke: true,
			revokeErr:  storageErr,
			wantStatus: http.StatusInternalServerError,
			wantClear:  true,
		},
		{
			name:       "update not found",
			session:    valid,
			wantUpdate: true,
			updateErr:  domain.ErrSessionNotFound,
			wantStatus: http.StatusUnauthorized,
			wantClear:  true,
		},
		{
			name:       "update failure",
			session:    valid,
			wantUpdate: true,
			updateErr:  storageErr,
			wantStatus: http.StatusInternalServerError,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			service := mock.NewMockSessionService(gomock.NewController(t))
			if !tt.noCookie {
				service.EXPECT().FindByToken(gomock.Any(), "token").Return(tt.session, tt.findErr)
			}
			if tt.wantRevoke {
				service.EXPECT().Revoke(gomock.Any(), tt.session.ID).Return(tt.revokeErr)
			}
			if tt.wantUpdate {
				service.EXPECT().UpdateIdle(gomock.Any(), tt.session.ID).Return(domain.Session{}, tt.updateErr)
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
			if !tt.noCookie {
				req.AddCookie(&http.Cookie{Name: "__Host-session", Value: "token"})
			}
			response := httptest.NewRecorder()
			WithAuth(service, fixedClock{now})(next).ServeHTTP(response, req)
			require.Equal(t, tt.wantStatus, response.Code)
			require.Equal(t, tt.wantStatus == http.StatusNoContent, called)
			cookies := response.Result().Cookies()
			if tt.wantClear {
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
