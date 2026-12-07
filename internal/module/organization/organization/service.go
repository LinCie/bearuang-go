package organization

import (
	"context"

	"bearuang/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockOrganizationRepository,memberService=MockMemberService,transactionManager=MockTransactionManager

type repository interface {
	Create(ctx context.Context, organization domain.Organization) (domain.Organization, error)
	ListByUser(ctx context.Context, userID string) ([]domain.Organization, error)
	FindByUser(ctx context.Context, organizationID, userID string) (domain.Organization, error)
	UpdateByUser(ctx context.Context, organization domain.Organization, userID string) (domain.Organization, error)
	DeleteByUser(ctx context.Context, organizationID, userID string) error
}

type transactionManager interface {
	InTransaction(ctx context.Context, fn func(context.Context) error) error
}

type memberService interface {
	Create(ctx context.Context, member domain.OrganizationMember) (domain.OrganizationMember, error)
}

type service struct {
	repository   repository
	transactions transactionManager
	members      memberService
}

func NewService(repository repository, transactions transactionManager, members memberService) *service {
	return &service{repository: repository, transactions: transactions, members: members}
}

func (s *service) Create(ctx context.Context, organization domain.Organization, creatorUserID string) (domain.Organization, error) {
	var created domain.Organization
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		created, err = s.repository.Create(ctx, organization)
		if err != nil {
			return err
		}

		member := domain.OrganizationMember{
			OrganizationID: created.ID,
			UserID:         creatorUserID,
		}
		_, err = s.members.Create(ctx, member)
		return err
	})
	if err != nil {
		return domain.Organization{}, err
	}
	return created, nil
}

func (s *service) ListByUser(ctx context.Context, userID string) ([]domain.Organization, error) {
	return s.repository.ListByUser(ctx, userID)
}

func (s *service) FindByUser(ctx context.Context, organizationID, userID string) (domain.Organization, error) {
	return s.repository.FindByUser(ctx, organizationID, userID)
}

func (s *service) UpdateByUser(ctx context.Context, organization domain.Organization, userID string) (domain.Organization, error) {
	return s.repository.UpdateByUser(ctx, organization, userID)
}

func (s *service) DeleteByUser(ctx context.Context, organizationID, userID string) error {
	return s.repository.DeleteByUser(ctx, organizationID, userID)
}
