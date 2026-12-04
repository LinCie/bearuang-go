package session

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/auth/session/mock"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name   string
		userID string
		result domain.Session
		err    error
	}{
		{name: "creates a session for a user", userID: "user-1", result: domain.Session{ID: "session-1", UserID: "user-1"}},
		{name: "storage failure", userID: "user-2", err: domain.ErrSessionStorageFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockRepository(gomock.NewController(t))
			var saved domain.Session
			repo.EXPECT().Create(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, session domain.Session) (domain.Session, error) {
				saved = session
				return tt.result, tt.err
			})
			before := time.Now()
			got, token, err := NewService(repo).Create(ctx, tt.userID)
			require.ErrorIs(t, err, tt.err)
			require.Equal(t, tt.result, got)
			require.Equal(t, tt.userID, saved.UserID)
			require.WithinRange(t, saved.CreatedAt, before, time.Now())
			require.Equal(t, saved.CreatedAt.Add(IdleTTL), saved.IdleExpiresAt)
			require.Equal(t, saved.CreatedAt.Add(AbsoluteTTL), saved.AbsoluteExpiresAt)
			if tt.err == nil {
				require.NotEmpty(t, token)
				hash := sha256.Sum256([]byte(token))
				require.Equal(t, hash[:], saved.TokenHash)
			} else {
				require.Empty(t, token)
			}
		})
	}
}

func TestService_FindByToken(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name   string
		token  string
		result domain.Session
		err    error
	}{
		{name: "finds an existing session", token: "existing-token", result: domain.Session{ID: "session-1", UserID: "user-1"}},
		{name: "token not found", token: "unknown-token", err: domain.ErrSessionNotFound},
		{name: "storage failure", token: "another-token", err: domain.ErrSessionStorageFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockRepository(gomock.NewController(t))
			repo.EXPECT().FindByHash(ctx, sha256.Sum256([]byte(tt.token))).Return(tt.result, tt.err)
			got, err := NewService(repo).FindByToken(ctx, tt.token)
			require.ErrorIs(t, err, tt.err)
			require.Equal(t, tt.result, got)
		})
	}
}

func TestService_UpdateIdle(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name   string
		id     string
		result domain.Session
		err    error
	}{
		{name: "updates an active session", id: "session-1", result: domain.Session{ID: "session-1"}},
		{name: "session not found or inactive", id: "session-2", err: domain.ErrSessionNotFound},
		{name: "storage failure", id: "session-3", err: domain.ErrSessionStorageFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockRepository(gomock.NewController(t))
			before := time.Now().UTC().Add(IdleTTL)
			repo.EXPECT().UpdateIdle(ctx, tt.id, gomock.Any()).DoAndReturn(func(_ context.Context, _ string, expiry time.Time) (domain.Session, error) {
				require.Equal(t, time.UTC, expiry.Location())
				require.WithinRange(t, expiry, before, time.Now().UTC().Add(IdleTTL))
				return tt.result, tt.err
			})
			got, err := NewService(repo).UpdateIdle(ctx, tt.id)
			require.ErrorIs(t, err, tt.err)
			require.Equal(t, tt.result, got)
		})
	}
}

func TestService_Revoke(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name string
		id   string
		err  error
	}{
		{name: "revokes a session", id: "session-1"},
		{name: "storage failure", id: "session-2", err: domain.ErrSessionStorageFailed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockRepository(gomock.NewController(t))
			repo.EXPECT().Revoke(ctx, tt.id).Return(tt.err)
			err := NewService(repo).Revoke(ctx, tt.id)
			require.ErrorIs(t, err, tt.err)
		})
	}
}
