package member

import (
	"context"

	"bearuang/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/repository.go -package=mock -mock_names=repository=MockRepository

type Service interface {
	Create(ctx context.Context, member domain.OrganizationMember) (domain.OrganizationMember, error)
	Find(ctx context.Context, organizationID, userID string) (domain.OrganizationMember, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]domain.OrganizationMember, error)
	Delete(ctx context.Context, organizationID, userID string) error
}

type repository interface {
	Create(ctx context.Context, member domain.OrganizationMember) (domain.OrganizationMember, error)
	Find(ctx context.Context, organizationID, userID string) (domain.OrganizationMember, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]domain.OrganizationMember, error)
	Delete(ctx context.Context, organizationID, userID string) error
}

type service struct {
	repository repository
}

func NewService(repository repository) *service {
	return &service{repository: repository}
}

func (s *service) Create(ctx context.Context, member domain.OrganizationMember) (domain.OrganizationMember, error) {
	return s.repository.Create(ctx, member)
}

func (s *service) Find(ctx context.Context, organizationID, userID string) (domain.OrganizationMember, error) {
	return s.repository.Find(ctx, organizationID, userID)
}

func (s *service) ListByOrganization(ctx context.Context, organizationID string) ([]domain.OrganizationMember, error) {
	return s.repository.ListByOrganization(ctx, organizationID)
}

func (s *service) Delete(ctx context.Context, organizationID, userID string) error {
	return s.repository.Delete(ctx, organizationID, userID)
}
