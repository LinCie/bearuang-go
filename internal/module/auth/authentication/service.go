package authentication

import (
	"context"
	"errors"

	"bearuang/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=userService=MockUserService,passwordHasher=MockPasswordHasher,sessionService=MockSessionService

type userService interface {
	Create(ctx context.Context, user domain.User) (domain.User, error)
	FindByEmail(ctx context.Context, email string) (domain.User, error)
}

type passwordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, password, hash string) (bool, error)
}

type sessionService interface {
	Create(ctx context.Context, userID string) (domain.Session, string, error)
}

type service struct {
	users    userService
	hasher   passwordHasher
	sessions sessionService
}

func NewService(
	users userService,
	hasher passwordHasher,
	sessions sessionService,
) *service {
	return &service{
		users:    users,
		hasher:   hasher,
		sessions: sessions,
	}
}

func (s *service) Login(ctx context.Context, email, password string) (domain.User, domain.Session, string, error) {
	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, domain.ErrUserNotFound) {
		return domain.User{}, domain.Session{}, "", ErrInvalidCredentials
	}
	if err != nil {
		return domain.User{}, domain.Session{}, "", err
	}

	valid, err := s.hasher.Verify(ctx, password, user.PasswordHash)
	if err != nil {
		return domain.User{}, domain.Session{}, "", err
	}
	if !valid {
		return domain.User{}, domain.Session{}, "", ErrInvalidCredentials
	}

	session, token, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return domain.User{}, domain.Session{}, "", err
	}
	return user, session, token, nil
}

func (s *service) Register(ctx context.Context, user domain.User, password string) (domain.User, domain.Session, string, error) {
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return domain.User{}, domain.Session{}, "", err
	}
	user.PasswordHash = hash
	user, err = s.users.Create(ctx, user)
	if err != nil {
		return domain.User{}, domain.Session{}, "", err
	}

	session, token, err := s.sessions.Create(ctx, user.ID)
	if err != nil {
		return domain.User{}, domain.Session{}, "", err
	}
	return user, session, token, nil
}
