package product

import (
	"context"
	"database/sql"
	"errors"

	"bearuang/internal/platform/database"
	"bearuang/internal/domain"
	"bearuang/internal/pagination"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"
)

const productColumns = `id, organization_id, name, description, status, created_by, created_at, updated_at, deleted_at`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, product domain.Product) (domain.Product, error) {
	query := `INSERT INTO products (organization_id, name, description, status, created_by)
		VALUES (:organization_id, :name, :description, :status, :created_by)
		RETURNING ` + productColumns
	return r.queryProduct(ctx, query, product)
}

func (r *postgresRepository) List(ctx context.Context, organizationID string, params ListParams) (pagination.Result[domain.Product], error) {
	const from = ` FROM products
		WHERE organization_id = $1 AND deleted_at IS NULL
		AND ($2 = '' OR name ILIKE '%' || $2 || '%' OR description ILIKE '%' || $2 || '%')
		AND ($3 = '' OR category_id IN (
			WITH RECURSIVE category_tree AS (
				SELECT id FROM categories
				WHERE organization_id = $1 AND id = NULLIF($3, '')::uuid
				UNION ALL
				SELECT child.id FROM categories AS child
				JOIN category_tree AS parent ON child.parent_id = parent.id
				WHERE child.organization_id = $1
			)
			SELECT id FROM category_tree
		))`
	var total int64
	if err := r.db.GetContext(ctx, &total, `SELECT COUNT(*)`+from, organizationID, params.Search, params.CategoryID); err != nil {
		return pagination.Result[domain.Product]{}, domain.ErrProductStorageFailed
	}

	query := `SELECT ` + productColumns + from + ` ORDER BY created_at, id LIMIT $4 OFFSET $5`
	products := make([]domain.Product, 0)
	if err := r.db.SelectContext(ctx, &products, query, organizationID, params.Search, params.CategoryID, params.Limit, params.Offset); err != nil {
		return pagination.Result[domain.Product]{}, domain.ErrProductStorageFailed
	}
	return pagination.Result[domain.Product]{Data: products, Total: total}, nil
}

func (r *postgresRepository) Find(ctx context.Context, organizationID, productID string) (domain.Product, error) {
	query := `SELECT ` + productColumns + `
		FROM products
		WHERE id = :id AND organization_id = :organization_id AND deleted_at IS NULL`
	return r.queryProduct(ctx, query, map[string]any{
		"id":              productID,
		"organization_id": organizationID,
	})
}

func (r *postgresRepository) FindAny(ctx context.Context, organizationID, productID string) (domain.Product, error) {
	query := `SELECT ` + productColumns + `
		FROM products
		WHERE id = :id AND organization_id = :organization_id`
	return r.queryProduct(ctx, query, map[string]any{
		"id":              productID,
		"organization_id": organizationID,
	})
}

func (r *postgresRepository) Update(ctx context.Context, product domain.Product) (domain.Product, error) {
	query := `UPDATE products
		SET name = :name, description = :description, status = :status, updated_at = CURRENT_TIMESTAMP
		WHERE id = :id AND organization_id = :organization_id AND deleted_at IS NULL
		RETURNING ` + productColumns
	return r.queryProduct(ctx, query, product)
}

func (r *postgresRepository) SoftDelete(ctx context.Context, organizationID, productID string) error {
	query := `UPDATE products
		SET deleted_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE id = :id AND organization_id = :organization_id AND deleted_at IS NULL`
	return r.execScopedDelete(ctx, query, organizationID, productID)
}

func (r *postgresRepository) PermanentDelete(ctx context.Context, organizationID, productID string) error {
	query := `DELETE FROM products
		WHERE id = :id AND organization_id = :organization_id AND deleted_at IS NOT NULL`
	return r.execScopedDelete(ctx, query, organizationID, productID)
}

func (r *postgresRepository) queryProduct(ctx context.Context, query string, args any) (domain.Product, error) {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, args)
	if err != nil {
		return domain.Product{}, domain.ErrProductStorageFailed
	}

	var product domain.Product
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&product); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Product{}, domain.ErrProductNotFound
		}
		return domain.Product{}, domain.ErrProductStorageFailed
	}
	return product, nil
}

func (r *postgresRepository) execScopedDelete(ctx context.Context, query, organizationID, productID string) error {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, map[string]any{
		"id":              productID,
		"organization_id": organizationID,
	})
	if err != nil {
		return domain.ErrProductStorageFailed
	}

	result, err := executor.ExecContext(ctx, boundQuery, boundArgs...)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return domain.ErrStockConflict
		}
		return domain.ErrProductStorageFailed
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return domain.ErrProductStorageFailed
	}
	if rowsAffected == 0 {
		return domain.ErrProductNotFound
	}
	return nil
}
