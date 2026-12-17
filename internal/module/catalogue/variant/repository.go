package variant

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

const variantColumns = `id, organization_id, product_id, name, description, price, currency, stock, sku, status, created_by, created_at, updated_at, deleted_at`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error) {
	exists, err := r.productExists(ctx, variant.OrganizationID, variant.ProductID)
	if err != nil {
		return domain.ProductVariant{}, err
	}
	if !exists {
		return domain.ProductVariant{}, domain.ErrProductNotFound
	}

	query := `INSERT INTO product_variants (organization_id, product_id, name, description, price, currency, stock, sku, status, created_by)
		VALUES (:organization_id, :product_id, :name, :description, :price, :currency, :stock, :sku, :status, :created_by)
		ON CONFLICT (organization_id, sku) DO NOTHING
		RETURNING ` + variantColumns

	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, variant)
	if err != nil {
		return domain.ProductVariant{}, domain.ErrProductVariantStorageFailed
	}

	var created domain.ProductVariant
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ProductVariant{}, domain.ErrProductVariantSKUConflict
		}
		return domain.ProductVariant{}, domain.ErrProductVariantStorageFailed
	}
	return created, nil
}

func (r *postgresRepository) ListByProductPaginated(ctx context.Context, organizationID, productID string, params pagination.Params) (pagination.Result[domain.ProductVariant], error) {
	const from = ` FROM product_variants
		WHERE organization_id = $1 AND product_id = $2 AND deleted_at IS NULL
		AND ($3 = '' OR name ILIKE '%' || $3 || '%' OR sku ILIKE '%' || $3 || '%' OR description ILIKE '%' || $3 || '%')`
	var total int64
	if err := r.db.GetContext(ctx, &total, `SELECT COUNT(*)`+from, organizationID, productID, params.Search); err != nil {
		return pagination.Result[domain.ProductVariant]{}, domain.ErrProductVariantStorageFailed
	}

	query := `SELECT ` + variantColumns + from + ` ORDER BY created_at, id LIMIT $4 OFFSET $5`
	variants := make([]domain.ProductVariant, 0)
	if err := r.db.SelectContext(ctx, &variants, query, organizationID, productID, params.Search, params.Limit, params.Offset); err != nil {
		return pagination.Result[domain.ProductVariant]{}, domain.ErrProductVariantStorageFailed
	}
	return pagination.Result[domain.ProductVariant]{Data: variants, Total: total}, nil
}

func (r *postgresRepository) ListByProduct(ctx context.Context, organizationID, productID string) ([]domain.ProductVariant, error) {
	query := `SELECT ` + variantColumns + `
		FROM product_variants
		WHERE organization_id = $1 AND product_id = $2 AND deleted_at IS NULL
		ORDER BY created_at, id`

	variants := make([]domain.ProductVariant, 0)
	if err := r.db.SelectContext(ctx, &variants, query, organizationID, productID); err != nil {
		return nil, domain.ErrProductVariantStorageFailed
	}
	return variants, nil
}

func (r *postgresRepository) Find(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error) {
	query := `SELECT ` + variantColumns + `
		FROM product_variants
		WHERE id = :id AND organization_id = :organization_id AND product_id = :product_id AND deleted_at IS NULL`
	return r.queryVariant(ctx, query, map[string]any{
		"id":              variantID,
		"organization_id": organizationID,
		"product_id":      productID,
	})
}

func (r *postgresRepository) FindAny(ctx context.Context, organizationID, productID, variantID string) (domain.ProductVariant, error) {
	query := `SELECT ` + variantColumns + `
		FROM product_variants
		WHERE id = :id AND organization_id = :organization_id AND product_id = :product_id`
	return r.queryVariant(ctx, query, map[string]any{
		"id":              variantID,
		"organization_id": organizationID,
		"product_id":      productID,
	})
}

func (r *postgresRepository) Update(ctx context.Context, variant domain.ProductVariant) (domain.ProductVariant, error) {
	query := `UPDATE product_variants
		SET name = :name, description = :description, price = :price, currency = :currency, stock = :stock, sku = :sku, status = :status, updated_at = CURRENT_TIMESTAMP
		WHERE id = :id AND organization_id = :organization_id AND product_id = :product_id AND deleted_at IS NULL
		RETURNING ` + variantColumns
	return r.queryVariant(ctx, query, variant)
}

func (r *postgresRepository) SoftDelete(ctx context.Context, organizationID, productID, variantID string) error {
	query := `UPDATE product_variants
		SET deleted_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE id = :id AND organization_id = :organization_id AND product_id = :product_id AND deleted_at IS NULL`
	return r.execScopedDelete(ctx, query, map[string]any{
		"id":              variantID,
		"organization_id": organizationID,
		"product_id":      productID,
	}, true)
}

func (r *postgresRepository) SoftDeleteByProduct(ctx context.Context, organizationID, productID string) ([]string, error) {
	query := `UPDATE product_variants
		SET deleted_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE organization_id = :organization_id AND product_id = :product_id AND deleted_at IS NULL
		RETURNING id`
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, map[string]any{
		"organization_id": organizationID,
		"product_id":      productID,
	})
	if err != nil {
		return nil, domain.ErrProductVariantStorageFailed
	}

	rows, err := executor.QueryxContext(ctx, boundQuery, boundArgs...)
	if err != nil {
		return nil, domain.ErrProductVariantStorageFailed
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, domain.ErrProductVariantStorageFailed
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, domain.ErrProductVariantStorageFailed
	}
	return ids, nil
}

func (r *postgresRepository) PermanentDelete(ctx context.Context, organizationID, productID, variantID string) error {
	query := `DELETE FROM product_variants
		WHERE id = :id AND organization_id = :organization_id AND product_id = :product_id AND deleted_at IS NOT NULL`
	return r.execScopedDelete(ctx, query, map[string]any{
		"id":              variantID,
		"organization_id": organizationID,
		"product_id":      productID,
	}, true)
}

func (r *postgresRepository) productExists(ctx context.Context, organizationID, productID string) (bool, error) {
	query := `SELECT EXISTS (
		SELECT 1 FROM products
		WHERE id = :product_id AND organization_id = :organization_id AND deleted_at IS NULL
	)`
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, map[string]any{
		"organization_id": organizationID,
		"product_id":      productID,
	})
	if err != nil {
		return false, domain.ErrProductVariantStorageFailed
	}

	var exists bool
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).Scan(&exists); err != nil {
		return false, domain.ErrProductVariantStorageFailed
	}
	return exists, nil
}

func (r *postgresRepository) queryVariant(ctx context.Context, query string, args any) (domain.ProductVariant, error) {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, args)
	if err != nil {
		return domain.ProductVariant{}, domain.ErrProductVariantStorageFailed
	}

	var variant domain.ProductVariant
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&variant); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ProductVariant{}, domain.ErrProductVariantNotFound
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ProductVariant{}, domain.ErrProductVariantSKUConflict
		}
		return domain.ProductVariant{}, domain.ErrProductVariantStorageFailed
	}
	return variant, nil
}

func (r *postgresRepository) execScopedDelete(ctx context.Context, query string, args map[string]any, requireAffected bool) error {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, args)
	if err != nil {
		return domain.ErrProductVariantStorageFailed
	}

	result, err := executor.ExecContext(ctx, boundQuery, boundArgs...)
	if err != nil {
		return domain.ErrProductVariantStorageFailed
	}
	if !requireAffected {
		return nil
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return domain.ErrProductVariantStorageFailed
	}
	if rowsAffected == 0 {
		return domain.ErrProductVariantNotFound
	}
	return nil
}
