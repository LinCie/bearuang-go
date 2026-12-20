package category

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

const categoryColumns = `id, organization_id, name, parent_id`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, category domain.Category) (domain.Category, error) {
	query := `INSERT INTO categories (organization_id, name, parent_id)
		VALUES (:organization_id, :name, :parent_id)
		RETURNING ` + categoryColumns
	return r.queryCategory(ctx, query, category)
}

func (r *postgresRepository) List(ctx context.Context, organizationID string, params pagination.Params) (pagination.Result[domain.Category], error) {
	const from = ` FROM categories
		WHERE organization_id = $1
		AND ($2 = '' OR name ILIKE '%' || $2 || '%')`

	var total int64
	if err := r.db.GetContext(ctx, &total, `SELECT COUNT(*)`+from, organizationID, params.Search); err != nil {
		return pagination.Result[domain.Category]{}, categoryError(err)
	}

	query := `SELECT ` + categoryColumns + from + ` ORDER BY name, id LIMIT $3 OFFSET $4`
	categories := make([]domain.Category, 0)
	if err := r.db.SelectContext(ctx, &categories, query, organizationID, params.Search, params.Limit, params.Offset); err != nil {
		return pagination.Result[domain.Category]{}, categoryError(err)
	}
	return pagination.Result[domain.Category]{Data: categories, Total: total}, nil
}

func (r *postgresRepository) Find(ctx context.Context, organizationID, categoryID string) (domain.Category, error) {
	query := `SELECT ` + categoryColumns + `
		FROM categories
		WHERE organization_id = :organization_id AND id = :id`
	return r.queryCategory(ctx, query, map[string]any{
		"organization_id": organizationID,
		"id":              categoryID,
	})
}

func (r *postgresRepository) LockHierarchy(ctx context.Context, organizationID string) error {
	executor := database.ExecutorFor(ctx, r.db)
	var lockedOrganizationID string
	err := executor.QueryRowxContext(
		ctx,
		`SELECT id FROM organizations WHERE id = $1 FOR UPDATE`,
		organizationID,
	).Scan(&lockedOrganizationID)
	if err != nil {
		return domain.ErrCategoryStorageFailed
	}
	return nil
}

func (r *postgresRepository) WouldCreateCycle(ctx context.Context, organizationID, categoryID, parentID string) (bool, error) {
	query := `WITH RECURSIVE parent_chain AS (
			SELECT id, parent_id
			FROM categories
			WHERE organization_id = $1 AND id = $3

			UNION ALL

			SELECT parent.id, parent.parent_id
			FROM categories AS parent
			JOIN parent_chain AS child ON parent.id = child.parent_id
			WHERE parent.organization_id = $1
		)
		SELECT EXISTS (
			SELECT 1
			FROM parent_chain
			WHERE id = $2
		)`

	executor := database.ExecutorFor(ctx, r.db)
	var createsCycle bool
	err := executor.QueryRowxContext(ctx, query, organizationID, categoryID, parentID).Scan(&createsCycle)
	if err != nil {
		return false, categoryError(err)
	}
	return createsCycle, nil
}

func (r *postgresRepository) Update(ctx context.Context, category domain.Category) (domain.Category, error) {
	query := `UPDATE categories
		SET name = :name, parent_id = :parent_id
		WHERE organization_id = :organization_id AND id = :id
		RETURNING ` + categoryColumns
	return r.queryCategory(ctx, query, category)
}

func (r *postgresRepository) Delete(ctx context.Context, organizationID, categoryID string) error {
	query := `DELETE FROM categories
		WHERE organization_id = :organization_id AND id = :id`

	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, map[string]any{
		"organization_id": organizationID,
		"id":              categoryID,
	})
	if err != nil {
		return domain.ErrCategoryStorageFailed
	}

	result, err := executor.ExecContext(ctx, boundQuery, boundArgs...)
	if err != nil {
		if isForeignKeyViolation(err) {
			return domain.ErrCategoryNotEmpty
		}
		return categoryError(err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return domain.ErrCategoryStorageFailed
	}
	if rowsAffected == 0 {
		return domain.ErrCategoryNotFound
	}
	return nil
}

func (r *postgresRepository) queryCategory(ctx context.Context, query string, args any) (domain.Category, error) {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, args)
	if err != nil {
		return domain.Category{}, domain.ErrCategoryStorageFailed
	}

	var category domain.Category
	err = executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&category)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Category{}, domain.ErrCategoryNotFound
		}
		return domain.Category{}, categoryError(err)
	}
	return category, nil
}

func categoryError(err error) error {
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) {
		switch postgresError.Code {
		case "22P02":
			return domain.ErrCategoryInvalidID
		case "23503":
			return domain.ErrCategoryNotFound
		case "23514":
			return domain.ErrCategoryConflict
		}
	}
	return domain.ErrCategoryStorageFailed
}

func isForeignKeyViolation(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && postgresError.Code == "23503"
}
