package user

import (
	"context"

	"bearuang/internal/domain"
)

type repository interface {
	Create(ctx context.Context, user domain.User) (domain.User, error)
	Find(ctx context.Context, id string) (domain.User, error)
	FindByEmail(ctx context.Context, email string) (domain.User, error)
}

type service struct {
	repository repository
}

func NewService(repository repository) *service {
	return &service{repository: repository}
}

func (s *service) Create(ctx context.Context, user domain.User) (domain.User, error) {
	return s.repository.Create(ctx, user)
}

func (s *service) Find(ctx context.Context, id string) (domain.User, error) {
	return s.repository.Find(ctx, id)
}

func (s *service) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	return s.repository.FindByEmail(ctx, email)
}
