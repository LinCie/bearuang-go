package category

import (
	"context"
	"strings"

	"bearuang/internal/domain"
	"bearuang/internal/pagination"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockCategoryRepository,transactionManager=MockTransactionManager,auditLogger=MockAuditLogger

type repository interface {
	Create(ctx context.Context, category domain.Category) (domain.Category, error)
	List(ctx context.Context, organizationID string, params pagination.Params) (pagination.Result[domain.Category], error)
	Find(ctx context.Context, organizationID, categoryID string) (domain.Category, error)
	LockHierarchy(ctx context.Context, organizationID string) error
	WouldCreateCycle(ctx context.Context, organizationID, categoryID, parentID string) (bool, error)
	Update(ctx context.Context, category domain.Category) (domain.Category, error)
	Delete(ctx context.Context, organizationID, categoryID string) error
}

type transactionManager interface {
	InTransaction(ctx context.Context, fn func(context.Context) error) error
}

type auditLogger interface {
	Record(ctx context.Context, actorID string, module domain.AuditModule, action domain.AuditAction, entityID string) (domain.AuditLog, error)
}

type service struct {
	repository   repository
	transactions transactionManager
	auditLogs    auditLogger
}

func NewService(repository repository, transactions transactionManager, auditLogs auditLogger) *service {
	return &service{repository: repository, transactions: transactions, auditLogs: auditLogs}
}

func (s *service) Create(ctx context.Context, category domain.Category, actorID string) (domain.Category, error) {
	category.Name = strings.TrimSpace(category.Name)
	if category.Name == "" {
		return domain.Category{}, domain.ErrCategoryInvalidInput
	}

	var created domain.Category
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		created, err = s.repository.Create(ctx, category)
		if err != nil {
			return err
		}

		_, err = s.auditLogs.Record(
			ctx,
			actorID,
			domain.AuditModuleCatalogueCategory,
			domain.AuditActionCreate,
			created.ID,
		)
		return err
	})
	if err != nil {
		return domain.Category{}, err
	}
	return created, nil
}

func (s *service) List(ctx context.Context, organizationID string, params pagination.Params) (pagination.Result[domain.Category], error) {
	return s.repository.List(ctx, organizationID, params)
}

func (s *service) Find(ctx context.Context, organizationID, categoryID string) (domain.Category, error) {
	return s.repository.Find(ctx, organizationID, categoryID)
}

func (s *service) Update(ctx context.Context, category domain.Category, actorID string) (domain.Category, error) {
	category.Name = strings.TrimSpace(category.Name)
	if category.Name == "" {
		return domain.Category{}, domain.ErrCategoryInvalidInput
	}

	var updated domain.Category
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		if err := s.repository.LockHierarchy(ctx, category.OrganizationID); err != nil {
			return err
		}

		if category.ParentID != nil {
			createsCycle, err := s.repository.WouldCreateCycle(ctx, category.OrganizationID, category.ID, *category.ParentID)
			if err != nil {
				return err
			}
			if createsCycle {
				return domain.ErrCategoryConflict
			}
		}

		var err error
		updated, err = s.repository.Update(ctx, category)
		if err != nil {
			return err
		}

		_, err = s.auditLogs.Record(
			ctx,
			actorID,
			domain.AuditModuleCatalogueCategory,
			domain.AuditActionUpdate,
			updated.ID,
		)
		return err
	})
	if err != nil {
		return domain.Category{}, err
	}
	return updated, nil
}

func (s *service) Delete(ctx context.Context, organizationID, categoryID, actorID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		if err := s.repository.Delete(ctx, organizationID, categoryID); err != nil {
			return err
		}

		_, err := s.auditLogs.Record(
			ctx,
			actorID,
			domain.AuditModuleCatalogueCategory,
			domain.AuditActionPermanentDelete,
			categoryID,
		)
		return err
	})
}

var _ Service = (*service)(nil)
