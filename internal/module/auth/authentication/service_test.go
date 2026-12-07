package authentication

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/auth/authentication/mock"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Login(t *testing.T) {
	ctx := context.Background()
	user := domain.User{ID: "user-1", Email: "user@example.com", PasswordHash: "hash"}
	session := domain.Session{ID: "session-1", UserID: user.ID}
	failure := errors.New("failure")
	for _, tt := range []struct {
		name       string
		findErr    error
		valid      bool
		verifyErr  error
		sessionErr error
		err        error
	}{
		{name: "logs in", valid: true},
		{name: "user not found", findErr: fmt.Errorf("lookup: %w", domain.ErrUserNotFound), err: ErrInvalidCredentials},
		{name: "user lookup failure", findErr: failure, err: failure},
		{name: "password verification failure", verifyErr: failure, err: failure},
		{name: "invalid password", err: ErrInvalidCredentials},
		{name: "session creation failure", valid: true, sessionErr: failure, err: failure},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			users := mock.NewMockUserService(ctrl)
			hasher := mock.NewMockPasswordHasher(ctrl)
			sessions := mock.NewMockSessionService(ctrl)
			users.EXPECT().FindByEmail(ctx, user.Email).Return(user, tt.findErr)
			if tt.findErr == nil {
				hasher.EXPECT().Verify(ctx, "password", user.PasswordHash).Return(tt.valid, tt.verifyErr)
				if tt.verifyErr == nil && tt.valid {
					sessions.EXPECT().Create(ctx, user.ID).Return(session, "token", tt.sessionErr)
				}
			}
			gotUser, gotSession, token, err := NewService(hasher, users, sessions).Login(ctx, user.Email, "password")
			require.ErrorIs(t, err, tt.err)
			if tt.err != nil {
				require.Equal(t, domain.User{}, gotUser)
				require.Equal(t, domain.Session{}, gotSession)
				require.Empty(t, token)
			} else {
				require.Equal(t, user, gotUser)
				require.Equal(t, session, gotSession)
				require.Equal(t, "token", token)
			}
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
	for _, tt := range []struct {
		name       string
		hashErr    error
		createErr  error
		sessionErr error
		err        error
	}{
		{name: "registers a user"},
		{name: "password hashing failure", hashErr: failure, err: failure},
		{name: "user creation failure", createErr: failure, err: failure},
		{name: "session creation failure", sessionErr: failure, err: failure},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			users := mock.NewMockUserService(ctrl)
			hasher := mock.NewMockPasswordHasher(ctrl)
			sessions := mock.NewMockSessionService(ctrl)
			hasher.EXPECT().Hash(ctx, "password").Return("hash", tt.hashErr)
			if tt.hashErr == nil {
				users.EXPECT().Create(ctx, hashed).Return(user, tt.createErr)
				if tt.createErr == nil {
					sessions.EXPECT().Create(ctx, user.ID).Return(session, "token", tt.sessionErr)
				}
			}
			gotUser, gotSession, token, err := NewService(hasher, users, sessions).Register(ctx, input, "password")
			require.ErrorIs(t, err, tt.err)
			if tt.err != nil {
				require.Equal(t, domain.User{}, gotUser)
				require.Equal(t, domain.Session{}, gotSession)
				require.Empty(t, token)
			} else {
				require.Equal(t, user, gotUser)
				require.Equal(t, session, gotSession)
				require.Equal(t, "token", token)
			}
		})
	}
}
