package session

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/auth/session/mock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	sessionResult := domain.Session{ID: "session-1", UserID: "user-1"}

	tests := []struct {
		name        string
		userID      string
		setupMock   func(mockRepo *mock.MockRepository, saved *domain.Session)
		wantSession domain.Session
		wantErr     error
	}{
		{
			name:   "creates a session for a user",
			userID: "user-1",
			setupMock: func(mockRepo *mock.MockRepository, saved *domain.Session) {
				mockRepo.EXPECT().Create(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, session domain.Session) (domain.Session, error) {
					*saved = session
					return sessionResult, nil
				})
			},
			wantSession: sessionResult,
			wantErr:     nil,
		},
		{
			name:   "storage failure",
			userID: "user-2",
			setupMock: func(mockRepo *mock.MockRepository, saved *domain.Session) {
				mockRepo.EXPECT().Create(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, session domain.Session) (domain.Session, error) {
					*saved = session
					return domain.Session{}, domain.ErrSessionStorageFailed
				})
			},
			wantErr: domain.ErrSessionStorageFailed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockRepository(gomock.NewController(t))
			var saved domain.Session
			tc.setupMock(mockRepo, &saved)

			service := NewService(mockRepo, fixedClock{now})

			// When
			got, token, err := service.Create(ctx, tc.userID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantSession, got)
			assert.Equal(t, tc.userID, saved.UserID)
			assert.Equal(t, now, saved.CreatedAt)
			assert.Equal(t, saved.CreatedAt.Add(IdleTTL), saved.IdleExpiresAt)
			assert.Equal(t, saved.CreatedAt.Add(AbsoluteTTL), saved.AbsoluteExpiresAt)
			if tc.wantErr == nil {
				require.NotEmpty(t, token)
				hash := sha256.Sum256([]byte(token))
				assert.Equal(t, hash[:], saved.TokenHash)
			} else {
				require.Empty(t, token)
			}
		})
	}
}

func TestService_FindByToken(t *testing.T) {
	ctx := context.Background()
	sessionResult := domain.Session{ID: "session-1", UserID: "user-1"}

	tests := []struct {
		name        string
		token       string
		setupMock   func(mockRepo *mock.MockRepository)
		wantSession domain.Session
		wantErr     error
	}{
		{
			name:  "finds an existing session",
			token: "existing-token",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().FindByHash(ctx, sha256.Sum256([]byte("existing-token"))).Return(sessionResult, nil)
			},
			wantSession: sessionResult,
			wantErr:     nil,
		},
		{
			name:  "token not found",
			token: "unknown-token",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().FindByHash(ctx, sha256.Sum256([]byte("unknown-token"))).Return(domain.Session{}, domain.ErrSessionNotFound)
			},
			wantErr: domain.ErrSessionNotFound,
		},
		{
			name:  "storage failure",
			token: "another-token",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().FindByHash(ctx, sha256.Sum256([]byte("another-token"))).Return(domain.Session{}, domain.ErrSessionStorageFailed)
			},
			wantErr: domain.ErrSessionStorageFailed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo, fixedClock{})

			// When
			got, err := service.FindByToken(ctx, tc.token)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantSession, got)
		})
	}
}

func TestService_UpdateIdle(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2025, 1, 1, 0, 0, 0, 0, time.FixedZone("test", 3600))
	sessionResult := domain.Session{ID: "session-1"}

	tests := []struct {
		name        string
		id          string
		setupMock   func(mockRepo *mock.MockRepository, t *testing.T)
		wantSession domain.Session
		wantErr     error
	}{
		{
			name: "updates an active session",
			id:   "session-1",
			setupMock: func(mockRepo *mock.MockRepository, t *testing.T) {
				mockRepo.EXPECT().UpdateIdle(ctx, "session-1", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, expiry time.Time) (domain.Session, error) {
					assert.Equal(t, time.UTC, expiry.Location())
					assert.Equal(t, now.UTC().Add(IdleTTL), expiry)
					return sessionResult, nil
				})
			},
			wantSession: sessionResult,
			wantErr:     nil,
		},
		{
			name: "session not found or inactive",
			id:   "session-2",
			setupMock: func(mockRepo *mock.MockRepository, t *testing.T) {
				mockRepo.EXPECT().UpdateIdle(ctx, "session-2", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, expiry time.Time) (domain.Session, error) {
					assert.Equal(t, time.UTC, expiry.Location())
					assert.Equal(t, now.UTC().Add(IdleTTL), expiry)
					return domain.Session{}, domain.ErrSessionNotFound
				})
			},
			wantErr: domain.ErrSessionNotFound,
		},
		{
			name: "storage failure",
			id:   "session-3",
			setupMock: func(mockRepo *mock.MockRepository, t *testing.T) {
				mockRepo.EXPECT().UpdateIdle(ctx, "session-3", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, expiry time.Time) (domain.Session, error) {
					assert.Equal(t, time.UTC, expiry.Location())
					assert.Equal(t, now.UTC().Add(IdleTTL), expiry)
					return domain.Session{}, domain.ErrSessionStorageFailed
				})
			},
			wantErr: domain.ErrSessionStorageFailed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockRepository(gomock.NewController(t))
			tc.setupMock(mockRepo, t)

			service := NewService(mockRepo, fixedClock{now})

			// When
			got, err := service.UpdateIdle(ctx, tc.id)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantSession, got)
		})
	}
}

func TestService_Revoke(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name      string
		id        string
		setupMock func(mockRepo *mock.MockRepository)
		wantErr   error
	}{
		{
			name: "revokes a session",
			id:   "session-1",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Revoke(ctx, "session-1").Return(nil)
			},
			wantErr: nil,
		},
		{
			name: "storage failure",
			id:   "session-2",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Revoke(ctx, "session-2").Return(domain.ErrSessionStorageFailed)
			},
			wantErr: domain.ErrSessionStorageFailed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo, fixedClock{})

			// When
			err := service.Revoke(ctx, tc.id)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}
