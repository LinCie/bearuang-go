package principal

import (
	"context"

	"bearuang/internal/domain"
)

type repository interface {
	Create(ctx context.Context, kind domain.PrincipalKind) (domain.Principal, error)
}

type service struct {
	repository repository
}

func NewService(repository repository) *service {
	return &service{repository: repository}
}

func (s *service) Create(ctx context.Context, kind domain.PrincipalKind) (domain.Principal, error) {
	return s.repository.Create(ctx, kind)
}
