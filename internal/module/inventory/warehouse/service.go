package warehouse

import (
	"context"
	"strings"

	"bearuang/internal/domain"
	"bearuang/internal/pagination"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockWarehouseRepository,transactionManager=MockTransactionManager,auditLogger=MockAuditLogger

type repository interface {
	Create(ctx context.Context, warehouse domain.Warehouse) (domain.Warehouse, error)
	List(ctx context.Context, organizationID string, params pagination.Params) (pagination.Result[domain.Warehouse], error)
	Find(ctx context.Context, organizationID, warehouseID string) (domain.Warehouse, error)
	FindAny(ctx context.Context, organizationID, warehouseID string) (domain.Warehouse, error)
	Update(ctx context.Context, warehouse domain.Warehouse) (domain.Warehouse, error)
	SoftDelete(ctx context.Context, organizationID, warehouseID string) error
	PermanentDelete(ctx context.Context, organizationID, warehouseID string) error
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
	return &service{
		repository:   repository,
		transactions: transactions,
		auditLogs:    auditLogs,
	}
}

func (s *service) Create(ctx context.Context, warehouse domain.Warehouse, actorID string) (domain.Warehouse, error) {
	warehouse.Name = strings.TrimSpace(warehouse.Name)
	if warehouse.Name == "" {
		return domain.Warehouse{}, domain.ErrWarehouseInvalidInput
	}

	var created domain.Warehouse
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		created, err = s.repository.Create(ctx, warehouse)
		if err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionCreate, created.ID)
		return err
	})
	if err != nil {
		return domain.Warehouse{}, err
	}
	return created, nil
}

func (s *service) List(ctx context.Context, organizationID string, params pagination.Params) (pagination.Result[domain.Warehouse], error) {
	return s.repository.List(ctx, organizationID, params)
}

func (s *service) Find(ctx context.Context, organizationID, warehouseID string) (domain.Warehouse, error) {
	return s.repository.Find(ctx, organizationID, warehouseID)
}

func (s *service) Update(ctx context.Context, warehouse domain.Warehouse, actorID string) (domain.Warehouse, error) {
	warehouse.Name = strings.TrimSpace(warehouse.Name)
	if warehouse.Name == "" {
		return domain.Warehouse{}, domain.ErrWarehouseInvalidInput
	}

	var updated domain.Warehouse
	err := s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		var err error
		updated, err = s.repository.Update(ctx, warehouse)
		if err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionUpdate, updated.ID)
		return err
	})
	if err != nil {
		return domain.Warehouse{}, err
	}
	return updated, nil
}

func (s *service) SoftDelete(ctx context.Context, organizationID, warehouseID, actorID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		if err := s.repository.SoftDelete(ctx, organizationID, warehouseID); err != nil {
			return err
		}
		_, err := s.auditLogs.Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionSoftDelete, warehouseID)
		return err
	})
}

func (s *service) PermanentDelete(ctx context.Context, organizationID, warehouseID, actorID string) error {
	return s.transactions.InTransaction(ctx, func(ctx context.Context) error {
		found, err := s.repository.FindAny(ctx, organizationID, warehouseID)
		if err != nil {
			return err
		}
		if found.DeletedAt == nil {
			return domain.ErrWarehouseNotSoftDeleted
		}
		if err := s.repository.PermanentDelete(ctx, organizationID, warehouseID); err != nil {
			return err
		}
		_, err = s.auditLogs.Record(ctx, actorID, domain.AuditModuleInventoryWarehouse, domain.AuditActionPermanentDelete, warehouseID)
		return err
	})
}

var _ Service = (*service)(nil)
