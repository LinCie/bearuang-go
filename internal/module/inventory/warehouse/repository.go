package warehouse

import (
	"context"
	"database/sql"
	"errors"

	"bearuang/internal/domain"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/database"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
)

const warehouseColumns = `id, organization_id, name, created_at, updated_at, deleted_at`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, warehouse domain.Warehouse) (domain.Warehouse, error) {
	query := `INSERT INTO warehouses (organization_id, name)
		VALUES (:organization_id, :name)
		RETURNING ` + warehouseColumns
	return r.queryWarehouse(ctx, query, warehouse)
}

func (r *postgresRepository) List(ctx context.Context, organizationID string, params pagination.Params) (pagination.Result[domain.Warehouse], error) {
	const from = ` FROM warehouses
		WHERE organization_id = $1 AND deleted_at IS NULL
		AND ($2 = '' OR name ILIKE '%' || $2 || '%')`

	var total int64
	if err := r.db.GetContext(ctx, &total, `SELECT COUNT(*)`+from, organizationID, params.Search); err != nil {
		return pagination.Result[domain.Warehouse]{}, warehouseError(err)
	}

	query := `SELECT ` + warehouseColumns + from + ` ORDER BY name, id LIMIT $3 OFFSET $4`
	warehouses := make([]domain.Warehouse, 0)
	if err := r.db.SelectContext(ctx, &warehouses, query, organizationID, params.Search, params.Limit, params.Offset); err != nil {
		return pagination.Result[domain.Warehouse]{}, warehouseError(err)
	}
	return pagination.Result[domain.Warehouse]{Data: warehouses, Total: total}, nil
}

func (r *postgresRepository) Find(ctx context.Context, organizationID, warehouseID string) (domain.Warehouse, error) {
	query := `SELECT ` + warehouseColumns + `
		FROM warehouses
		WHERE id = :id AND organization_id = :organization_id AND deleted_at IS NULL`
	return r.queryWarehouse(ctx, query, map[string]any{
		"id":              warehouseID,
		"organization_id": organizationID,
	})
}

func (r *postgresRepository) FindAny(ctx context.Context, organizationID, warehouseID string) (domain.Warehouse, error) {
	query := `SELECT ` + warehouseColumns + `
		FROM warehouses
		WHERE id = :id AND organization_id = :organization_id`
	return r.queryWarehouse(ctx, query, map[string]any{
		"id":              warehouseID,
		"organization_id": organizationID,
	})
}

func (r *postgresRepository) Update(ctx context.Context, warehouse domain.Warehouse) (domain.Warehouse, error) {
	query := `UPDATE warehouses
		SET name = :name, updated_at = CURRENT_TIMESTAMP
		WHERE id = :id AND organization_id = :organization_id AND deleted_at IS NULL
		RETURNING ` + warehouseColumns
	return r.queryWarehouse(ctx, query, warehouse)
}

func (r *postgresRepository) SoftDelete(ctx context.Context, organizationID, warehouseID string) error {
	executor := database.ExecutorFor(ctx, r.db)
	// Lock the warehouse before checking balances so READ COMMITTED sees committed stock changes.
	var exists int
	err := executor.QueryRowxContext(
		ctx,
		`SELECT 1 FROM warehouses WHERE id = $1 AND organization_id = $2 AND deleted_at IS NULL FOR UPDATE`,
		warehouseID,
		organizationID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrWarehouseNotFound
	}
	if err != nil {
		return warehouseError(err)
	}

	var hasStock bool
	if err := executor.QueryRowxContext(
		ctx,
		`SELECT EXISTS (SELECT 1 FROM warehouse_stocks WHERE organization_id = $1 AND warehouse_id = $2 AND quantity > 0)`,
		organizationID,
		warehouseID,
	).Scan(&hasStock); err != nil {
		return warehouseError(err)
	}
	if hasStock {
		return domain.ErrStockConflict
	}

	query := `UPDATE warehouses
		SET deleted_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE id = :id AND organization_id = :organization_id AND deleted_at IS NULL`
	return r.execScopedDelete(ctx, query, organizationID, warehouseID)
}

func (r *postgresRepository) PermanentDelete(ctx context.Context, organizationID, warehouseID string) error {
	query := `DELETE FROM warehouses
		WHERE id = :id AND organization_id = :organization_id AND deleted_at IS NOT NULL`
	return r.execScopedDelete(ctx, query, organizationID, warehouseID)
}

func (r *postgresRepository) queryWarehouse(ctx context.Context, query string, args any) (domain.Warehouse, error) {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, args)
	if err != nil {
		return domain.Warehouse{}, domain.ErrWarehouseStorageFailed
	}

	var warehouse domain.Warehouse
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&warehouse); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Warehouse{}, domain.ErrWarehouseNotFound
		}
		return domain.Warehouse{}, warehouseError(err)
	}
	return warehouse, nil
}

func (r *postgresRepository) execScopedDelete(ctx context.Context, query, organizationID, warehouseID string) error {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, map[string]any{
		"id":              warehouseID,
		"organization_id": organizationID,
	})
	if err != nil {
		return domain.ErrWarehouseStorageFailed
	}

	result, err := executor.ExecContext(ctx, boundQuery, boundArgs...)
	if err != nil {
		return warehouseError(err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return domain.ErrWarehouseStorageFailed
	}
	if rowsAffected == 0 {
		return domain.ErrWarehouseNotFound
	}
	return nil
}

func warehouseError(err error) error {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) {
		switch postgresError.Code {
		case "22P02":
			return domain.ErrWarehouseInvalidID
		case "23514":
			return domain.ErrWarehouseInvalidInput
		case "23503":
			return domain.ErrStockConflict
		}
	}
	return domain.ErrWarehouseStorageFailed
}
