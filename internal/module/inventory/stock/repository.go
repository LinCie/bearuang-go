package stock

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

const stockMovementColumns = `id, organization_id, warehouse_id, variant_id, type, quantity, reason, created_by, created_at,
 COALESCE(CAST(unit_cost AS text), '') AS unit_cost, COALESCE(CAST(value_change AS text), '') AS value_change,
 COALESCE(quantity_after, 0) AS quantity_after, COALESCE(CAST(inventory_value_after AS text), '') AS inventory_value_after`

type postgresRepository struct{ db *sqlx.DB }

func NewRepository(db *sqlx.DB) *postgresRepository { return &postgresRepository{db: db} }

func (r *postgresRepository) LockWarehouse(ctx context.Context, organizationID, warehouseID string) error {
	executor := database.ExecutorFor(ctx, r.db)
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
	return err
}

func (r *postgresRepository) GetValuation(ctx context.Context, organizationID, variantID string) (domain.StockValuation, error) {
	var balance domain.StockValuation
	var value sql.NullString
	err := database.ExecutorFor(ctx, r.db).QueryRowxContext(ctx, `SELECT v.stock, s.inventory_value::text
		FROM product_variants v LEFT JOIN stock_valuations s
		ON s.organization_id = v.organization_id AND s.variant_id = v.id
		WHERE v.organization_id = $1 AND v.id = $2`, organizationID, variantID).Scan(&balance.Quantity, &value)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.StockValuation{}, domain.ErrProductVariantNotFound
	}
	if err != nil {
		return domain.StockValuation{}, err
	}
	if !value.Valid && balance.Quantity > 0 {
		return domain.StockValuation{}, domain.ErrStockValuationMissing
	}
	balance.InventoryValue = value.String
	if !value.Valid {
		balance.InventoryValue = "0.000000"
	}
	return balance, nil
}

func (r *postgresRepository) SaveValuation(ctx context.Context, organizationID, variantID, inventoryValue string) error {
	_, err := database.ExecutorFor(ctx, r.db).ExecContext(ctx, `INSERT INTO stock_valuations (organization_id, variant_id, inventory_value)
		VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, variant_id) DO UPDATE
		SET inventory_value = EXCLUDED.inventory_value, updated_at = CURRENT_TIMESTAMP`, organizationID, variantID, inventoryValue)
	return err
}

func (r *postgresRepository) LockVariant(ctx context.Context, organizationID, variantID string) error {
	executor := database.ExecutorFor(ctx, r.db)
	// Lock the parent product before the variant to match product.SoftDelete's lock order.
	var productID string
	err := executor.QueryRowxContext(
		ctx,
		`SELECT id FROM products
		WHERE id = (SELECT product_id FROM product_variants WHERE id = $1 AND organization_id = $2)
		AND organization_id = $2 AND deleted_at IS NULL
		FOR UPDATE`,
		variantID,
		organizationID,
	).Scan(&productID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrProductVariantNotFound
	}
	if err != nil {
		return err
	}

	var exists int
	err = executor.QueryRowxContext(
		ctx,
		`SELECT 1 FROM product_variants
		WHERE id = $1 AND organization_id = $2 AND product_id = $3 AND deleted_at IS NULL
		FOR UPDATE`,
		variantID,
		organizationID,
		productID,
	).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrProductVariantNotFound
	}
	return err
}

func (r *postgresRepository) IncreaseWarehouseStock(ctx context.Context, organizationID, warehouseID, variantID string, quantity int) error {
	executor := database.ExecutorFor(ctx, r.db)
	_, err := executor.ExecContext(
		ctx,
		`INSERT INTO warehouse_stocks (organization_id, warehouse_id, variant_id, quantity)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (organization_id, warehouse_id, variant_id)
		DO UPDATE SET quantity = warehouse_stocks.quantity + EXCLUDED.quantity, updated_at = CURRENT_TIMESTAMP`,
		organizationID,
		warehouseID,
		variantID,
		quantity,
	)
	if isNumericOutOfRange(err) {
		return domain.ErrStockCapacityExceeded
	}
	return err
}

func (r *postgresRepository) DecreaseWarehouseStock(ctx context.Context, organizationID, warehouseID, variantID string, quantity int) error {
	executor := database.ExecutorFor(ctx, r.db)
	result, err := executor.ExecContext(
		ctx,
		`UPDATE warehouse_stocks
		SET quantity = quantity - $4, updated_at = CURRENT_TIMESTAMP
		WHERE organization_id = $1 AND warehouse_id = $2 AND variant_id = $3 AND quantity >= $4`,
		organizationID,
		warehouseID,
		variantID,
		quantity,
	)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return domain.ErrInsufficientStock
	}
	return nil
}

func (r *postgresRepository) ApplyVariantStockChange(ctx context.Context, organizationID, variantID string, delta int) error {
	executor := database.ExecutorFor(ctx, r.db)
	result, err := executor.ExecContext(
		ctx,
		`UPDATE product_variants
		SET stock = stock + $3, updated_at = CURRENT_TIMESTAMP
		WHERE organization_id = $1 AND id = $2`,
		organizationID,
		variantID,
		delta,
	)
	if isNumericOutOfRange(err) {
		return domain.ErrStockCapacityExceeded
	}
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return domain.ErrProductVariantNotFound
	}
	return nil
}

func (r *postgresRepository) CreateMovement(ctx context.Context, movement domain.StockMovement) (domain.StockMovement, error) {
	executor := database.ExecutorFor(ctx, r.db)
	query := `INSERT INTO stock_movements (organization_id, warehouse_id, variant_id, type, quantity, reason, created_by,
		unit_cost, value_change, quantity_after, inventory_value_after)
		VALUES (:organization_id, :warehouse_id, :variant_id, :type, :quantity, :reason, :created_by,
		:unit_cost, :value_change, :quantity_after, :inventory_value_after)
		RETURNING ` + stockMovementColumns
	boundQuery, boundArgs, err := executor.BindNamed(query, movement)
	if err != nil {
		return domain.StockMovement{}, err
	}

	var created domain.StockMovement
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&created); err != nil {
		return domain.StockMovement{}, err
	}
	return created, nil
}

func (r *postgresRepository) ListWarehouseStocks(ctx context.Context, organizationID, warehouseID string, params pagination.Params) (pagination.Result[WarehouseStockItem], error) {
	var page pagination.Result[WarehouseStockItem]
	var exists int
	err := r.db.GetContext(ctx, &exists, `SELECT 1 FROM warehouses
		WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL`, organizationID, warehouseID)
	if errors.Is(err, sql.ErrNoRows) {
		return page, domain.ErrWarehouseNotFound
	}
	if err != nil {
		return page, err
	}

	const from = ` FROM warehouse_stocks s
		JOIN product_variants v ON v.organization_id = s.organization_id AND v.id = s.variant_id
		JOIN products p ON p.organization_id = v.organization_id AND p.id = v.product_id
		WHERE s.organization_id = $1 AND s.warehouse_id = $2 AND s.quantity > 0
		AND v.deleted_at IS NULL AND p.deleted_at IS NULL`
	if err := r.db.GetContext(ctx, &page.Total, `SELECT count(*)`+from, organizationID, warehouseID); err != nil {
		return page, err
	}
	query := `SELECT p.id AS product_id, p.name AS product_name, v.id AS variant_id,
		v.name AS variant_name, v.sku, s.quantity` + from + ` ORDER BY p.name, v.name, v.id LIMIT $3 OFFSET $4`
	page.Data = make([]WarehouseStockItem, 0)
	if err := r.db.SelectContext(ctx, &page.Data, query, organizationID, warehouseID, params.Limit, params.Offset); err != nil {
		return pagination.Result[WarehouseStockItem]{}, err
	}
	return page, nil
}

func (r *postgresRepository) ListVariantStocks(ctx context.Context, organizationID, productID, variantID string, params pagination.Params) (pagination.Result[VariantStockItem], error) {
	var page pagination.Result[VariantStockItem]
	var exists int
	err := r.db.GetContext(ctx, &exists, `SELECT 1 FROM product_variants v
		JOIN products p ON p.organization_id = v.organization_id AND p.id = v.product_id
		WHERE v.organization_id = $1 AND v.product_id = $2 AND v.id = $3
		AND v.deleted_at IS NULL AND p.deleted_at IS NULL`, organizationID, productID, variantID)
	if errors.Is(err, sql.ErrNoRows) {
		return page, domain.ErrProductVariantNotFound
	}
	if err != nil {
		return page, err
	}

	const visible = ` WHERE w.organization_id = $1 AND w.deleted_at IS NULL`
	if err := r.db.GetContext(ctx, &page.Total, `SELECT count(*) FROM warehouses w`+visible, organizationID); err != nil {
		return page, err
	}
	query := `SELECT w.id AS warehouse_id, w.name AS warehouse_name, COALESCE(s.quantity, 0) AS quantity
		FROM warehouses w LEFT JOIN warehouse_stocks s
		ON s.organization_id = w.organization_id AND s.warehouse_id = w.id AND s.variant_id = $2` + visible + `
		ORDER BY w.name, w.id LIMIT $3 OFFSET $4`
	page.Data = make([]VariantStockItem, 0)
	if err := r.db.SelectContext(ctx, &page.Data, query, organizationID, variantID, params.Limit, params.Offset); err != nil {
		return pagination.Result[VariantStockItem]{}, err
	}
	return page, nil
}

func (r *postgresRepository) ListMovements(ctx context.Context, organizationID string, filter MovementFilter, params pagination.Params) (pagination.Result[domain.StockMovement], error) {
	const from = ` FROM stock_movements
		WHERE organization_id = $1
		AND ($2::text = '' OR warehouse_id = NULLIF($2, '')::uuid)
		AND ($3::text = '' OR variant_id = NULLIF($3, '')::uuid)
		AND ($4::text = '' OR type = $4)`
	args := []any{organizationID, filter.WarehouseID, filter.VariantID, filter.Type}
	var total int64
	if err := r.db.GetContext(ctx, &total, `SELECT count(*)`+from, args...); err != nil {
		return pagination.Result[domain.StockMovement]{}, err
	}

	query := `SELECT ` + stockMovementColumns + from + ` ORDER BY created_at DESC, id DESC LIMIT $5 OFFSET $6`
	movements := make([]domain.StockMovement, 0)
	if err := r.db.SelectContext(ctx, &movements, query, append(args, params.Limit, params.Offset)...); err != nil {
		return pagination.Result[domain.StockMovement]{}, err
	}
	return pagination.Result[domain.StockMovement]{Data: movements, Total: total}, nil
}

func (r *postgresRepository) FindMovement(ctx context.Context, organizationID, movementID string) (domain.StockMovement, error) {
	query := `SELECT ` + stockMovementColumns + ` FROM stock_movements WHERE organization_id = $1 AND id = $2`
	var movement domain.StockMovement
	err := r.db.GetContext(ctx, &movement, query, organizationID, movementID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.StockMovement{}, domain.ErrStockMovementNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
		return domain.StockMovement{}, domain.ErrStockInvalidInput
	}
	return movement, err
}

func isNumericOutOfRange(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "22003"
}
