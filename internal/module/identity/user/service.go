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

type transactionManager interface {
	InTransaction(ctx context.Context, fn func(context.Context) error) error
}

type principalService interface {
	Create(ctx context.Context, kind domain.PrincipalKind) (domain.Principal, error)
}

type service struct {
	repository   repository
	transactions transactionManager
	principals   principalService
}

func NewService(
	repository repository,
	transactions transactionManager,
	principals principalService,
) *service {
	return &service{
		repository:   repository,
		transactions: transactions,
		principals:   principals,
	}
}

func (s *service) Create(ctx context.Context, user domain.User) (domain.User, error) {
	var created domain.User
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		principal, err := s.principals.Create(ctx, domain.PrincipalKindUser)
		if err != nil {
			return err
		}
		user.ID = principal.ID

		created, err = s.repository.Create(ctx, user)
		return err
	})
	if err != nil {
		return domain.User{}, err
	}
	return created, nil
}

func (s *service) Find(ctx context.Context, id string) (domain.User, error) {
	return s.repository.Find(ctx, id)
}

func (s *service) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	return s.repository.FindByEmail(ctx, email)
}
