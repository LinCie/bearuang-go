package authentication

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/auth/authentication/mock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Login(t *testing.T) {
	ctx := context.Background()
	user := domain.User{ID: "user-1", Email: "user@example.com", PasswordHash: "hash"}
	session := domain.Session{ID: "session-1", UserID: user.ID}
	failure := errors.New("failure")

	tests := []struct {
		name      string
		setupMock func(
			mockUsers *mock.MockUserService,
			mockHasher *mock.MockPasswordHasher,
			mockSessions *mock.MockSessionService,
		)
		wantUser    domain.User
		wantSession domain.Session
		wantToken   string
		wantErr     error
	}{
		{
			name: "logs in",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockUsers.EXPECT().FindByEmail(ctx, user.Email).Return(user, nil)
				mockHasher.EXPECT().Verify(ctx, "password", user.PasswordHash).Return(true, nil)
				mockSessions.EXPECT().Create(ctx, user.ID).Return(session, "token", nil)
			},
			wantUser:    user,
			wantSession: session,
			wantToken:   "token",
			wantErr:     nil,
		},
		{
			name: "user not found",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockUsers.EXPECT().FindByEmail(ctx, user.Email).Return(user, fmt.Errorf("lookup: %w", domain.ErrUserNotFound))
			},
			wantErr: ErrInvalidCredentials,
		},
		{
			name: "user lookup failure",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockUsers.EXPECT().FindByEmail(ctx, user.Email).Return(user, failure)
			},
			wantErr: failure,
		},
		{
			name: "password verification failure",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockUsers.EXPECT().FindByEmail(ctx, user.Email).Return(user, nil)
				mockHasher.EXPECT().Verify(ctx, "password", user.PasswordHash).Return(false, failure)
			},
			wantErr: failure,
		},
		{
			name: "invalid password",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockUsers.EXPECT().FindByEmail(ctx, user.Email).Return(user, nil)
				mockHasher.EXPECT().Verify(ctx, "password", user.PasswordHash).Return(false, nil)
			},
			wantErr: ErrInvalidCredentials,
		},
		{
			name: "session creation failure",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockUsers.EXPECT().FindByEmail(ctx, user.Email).Return(user, nil)
				mockHasher.EXPECT().Verify(ctx, "password", user.PasswordHash).Return(true, nil)
				mockSessions.EXPECT().Create(ctx, user.ID).Return(session, "token", failure)
			},
			wantErr: failure,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockUsers := mock.NewMockUserService(ctrl)
			mockHasher := mock.NewMockPasswordHasher(ctrl)
			mockSessions := mock.NewMockSessionService(ctrl)
			tc.setupMock(mockUsers, mockHasher, mockSessions)

			service := NewService(mockHasher, mockUsers, mockSessions)

			// When
			gotUser, gotSession, token, err := service.Login(ctx, user.Email, "password")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantUser, gotUser)
			assert.Equal(t, tc.wantSession, gotSession)
			assert.Equal(t, tc.wantToken, token)
		})
	}
}

func TestService_Register(t *testing.T) {
	ctx := context.Background()
	input := domain.User{DisplayName: "User", Email: "user@example.com"}
	hashed := input
	hashed.PasswordHash = "hash"
	user := hashed
	user.ID = "user-1"
	session := domain.Session{ID: "session-1", UserID: user.ID}
	failure := errors.New("failure")

	tests := []struct {
		name      string
		setupMock func(
			mockUsers *mock.MockUserService,
			mockHasher *mock.MockPasswordHasher,
			mockSessions *mock.MockSessionService,
		)
		wantUser    domain.User
		wantSession domain.Session
		wantToken   string
		wantErr     error
	}{
		{
			name: "registers a user",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockHasher.EXPECT().Hash(ctx, "password").Return("hash", nil)
				mockUsers.EXPECT().Create(ctx, hashed).Return(user, nil)
				mockSessions.EXPECT().Create(ctx, user.ID).Return(session, "token", nil)
			},
			wantUser:    user,
			wantSession: session,
			wantToken:   "token",
			wantErr:     nil,
		},
		{
			name: "password hashing failure",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockHasher.EXPECT().Hash(ctx, "password").Return("hash", failure)
			},
			wantErr: failure,
		},
		{
			name: "user creation failure",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockHasher.EXPECT().Hash(ctx, "password").Return("hash", nil)
				mockUsers.EXPECT().Create(ctx, hashed).Return(user, failure)
			},
			wantErr: failure,
		},
		{
			name: "session creation failure",
			setupMock: func(
				mockUsers *mock.MockUserService,
				mockHasher *mock.MockPasswordHasher,
				mockSessions *mock.MockSessionService,
			) {
				mockHasher.EXPECT().Hash(ctx, "password").Return("hash", nil)
				mockUsers.EXPECT().Create(ctx, hashed).Return(user, nil)
				mockSessions.EXPECT().Create(ctx, user.ID).Return(session, "token", failure)
			},
			wantErr: failure,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			ctrl := gomock.NewController(t)
			mockUsers := mock.NewMockUserService(ctrl)
			mockHasher := mock.NewMockPasswordHasher(ctrl)
			mockSessions := mock.NewMockSessionService(ctrl)
			tc.setupMock(mockUsers, mockHasher, mockSessions)

			service := NewService(mockHasher, mockUsers, mockSessions)

			// When
			gotUser, gotSession, token, err := service.Register(ctx, input, "password")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantUser, gotUser)
			assert.Equal(t, tc.wantSession, gotSession)
			assert.Equal(t, tc.wantToken, token)
		})
	}
}
