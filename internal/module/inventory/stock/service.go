package stock

import (
	"context"
	"math"
	"strings"

	"bearuang/internal/domain"
	"bearuang/internal/pagination"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockStockRepository,transactionManager=MockTransactionManager,auditLogger=MockAuditLogger
type repository interface {
	ListWarehouseStocks(context.Context, string, string, pagination.Params) (pagination.Result[WarehouseStockItem], error)
	ListVariantStocks(context.Context, string, string, string, pagination.Params) (pagination.Result[VariantStockItem], error)
	ListMovements(context.Context, string, MovementFilter, pagination.Params) (pagination.Result[domain.StockMovement], error)
	FindMovement(context.Context, string, string) (domain.StockMovement, error)
	LockWarehouse(ctx context.Context, organizationID, warehouseID string) error
	GetValuation(ctx context.Context, organizationID, variantID string) (domain.StockValuation, error)
	SaveValuation(ctx context.Context, organizationID, variantID, inventoryValue string) error
	LockVariant(ctx context.Context, organizationID, variantID string) error
	IncreaseWarehouseStock(ctx context.Context, organizationID, warehouseID, variantID string, quantity int) error
	DecreaseWarehouseStock(ctx context.Context, organizationID, warehouseID, variantID string, quantity int) error
	ApplyVariantStockChange(ctx context.Context, organizationID, variantID string, delta int) error
	CreateMovement(ctx context.Context, movement domain.StockMovement) (domain.StockMovement, error)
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

func NewService(repo repository, transactions transactionManager, auditLogs auditLogger) *service {
	return &service{repository: repo, transactions: transactions, auditLogs: auditLogs}
}

func (s *service) CreateMovement(ctx context.Context, movement domain.StockMovement) (domain.StockMovement, error) {
	normalized, err := normalizeMovement(movement)
	if err != nil {
		return domain.StockMovement{}, err
	}

	delta := normalized.Delta()
	var created domain.StockMovement
	err = s.transactions.InTransaction(ctx, func(txCtx context.Context) error {
		if err := s.repository.LockWarehouse(txCtx, normalized.OrganizationID, normalized.WarehouseID); err != nil {
			return err
		}
		if err := s.repository.LockVariant(txCtx, normalized.OrganizationID, normalized.VariantID); err != nil {
			return err
		}
		before, err := s.repository.GetValuation(txCtx, normalized.OrganizationID, normalized.VariantID)
		if err != nil {
			return err
		}
		normalized.MovementValuation, err = calculateValuation(before, normalized)
		if err != nil {
			return err
		}
		if delta > 0 {
			if err := s.repository.IncreaseWarehouseStock(txCtx, normalized.OrganizationID, normalized.WarehouseID, normalized.VariantID, normalized.Quantity); err != nil {
				return err
			}
		} else {
			if err := s.repository.DecreaseWarehouseStock(txCtx, normalized.OrganizationID, normalized.WarehouseID, normalized.VariantID, normalized.Quantity); err != nil {
				return err
			}
		}
		if err := s.repository.ApplyVariantStockChange(txCtx, normalized.OrganizationID, normalized.VariantID, delta); err != nil {
			return err
		}
		if err := s.repository.SaveValuation(txCtx, normalized.OrganizationID, normalized.VariantID, normalized.InventoryValueAfter); err != nil {
			return err
		}
		created, err = s.repository.CreateMovement(txCtx, normalized)
		if err != nil {
			return err
		}
		_, err = s.auditLogs.Record(txCtx, normalized.CreatedBy, domain.AuditModuleInventoryStockMovement, domain.AuditActionCreate, created.ID)
		return err
	})
	if err != nil {
		return domain.StockMovement{}, err
	}
	return created, nil
}

func (s *service) ListWarehouseStocks(ctx context.Context, organizationID, warehouseID string, params pagination.Params) (pagination.Result[WarehouseStockItem], error) {
	return s.repository.ListWarehouseStocks(ctx, organizationID, warehouseID, params)
}

func (s *service) ListVariantStocks(ctx context.Context, organizationID, productID, variantID string, params pagination.Params) (pagination.Result[VariantStockItem], error) {
	return s.repository.ListVariantStocks(ctx, organizationID, productID, variantID, params)
}

func (s *service) ListMovements(ctx context.Context, organizationID string, filter MovementFilter, params pagination.Params) (pagination.Result[domain.StockMovement], error) {
	return s.repository.ListMovements(ctx, organizationID, filter, params)
}

func (s *service) FindMovement(ctx context.Context, organizationID, movementID string) (domain.StockMovement, error) {
	return s.repository.FindMovement(ctx, organizationID, movementID)
}

func normalizeMovement(movement domain.StockMovement) (domain.StockMovement, error) {
	if movement.OrganizationID == "" || movement.CreatedBy == "" || movement.WarehouseID == "" || movement.VariantID == "" {
		return domain.StockMovement{}, domain.ErrStockInvalidInput
	}
	if movement.Quantity < 1 || movement.Quantity > math.MaxInt32 {
		return domain.StockMovement{}, domain.ErrStockInvalidInput
	}
	if err := validateCost(movement); err != nil {
		return domain.StockMovement{}, err
	}
	switch movement.Type {
	case domain.StockMovementTypePurchase, domain.StockMovementTypeSale:
		return movement, nil
	case domain.StockMovementTypeAdjustmentIncrease, domain.StockMovementTypeAdjustmentDecrease:
		reason, err := normalizeAdjustmentReason(movement.Type, movement.Reason)
		if err != nil {
			return domain.StockMovement{}, err
		}
		movement.Reason = reason
		return movement, nil
	default:
		return domain.StockMovement{}, domain.ErrStockInvalidInput
	}
}

func normalizeAdjustmentReason(movementType domain.StockMovementType, reason *string) (*string, error) {
	if movementType != domain.StockMovementTypeAdjustmentIncrease && movementType != domain.StockMovementTypeAdjustmentDecrease {
		return reason, nil
	}
	if reason == nil {
		return nil, domain.ErrStockInvalidInput
	}
	trimmed := strings.TrimSpace(*reason)
	if trimmed == "" {
		return nil, domain.ErrStockInvalidInput
	}
	return &trimmed, nil
}

var _ Service = (*service)(nil)
