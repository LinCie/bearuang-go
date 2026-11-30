package authentication

import (
	"context"

	"bearuang/internal/domain"
)

type userService interface {
	Create(ctx context.Context, user domain.User) (domain.User, error)
	Find(ctx context.Context, id string) (domain.User, error)
	FindByEmail(ctx context.Context, email string) (domain.User, error)
}

type passwordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, password, hash string) (bool, error)
}

type sessionService interface {
	Create(ctx context.Context, session domain.Session) (domain.Session, error)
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
