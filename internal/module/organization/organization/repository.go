package organization

import (
	"context"
	"database/sql"
	"errors"

	"bearuang/internal/platform/database"
	"bearuang/internal/domain"

	"github.com/jmoiron/sqlx"
)

const organizationColumns = `id, name, slug, created_at, updated_at, deleted_at`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, organization domain.Organization) (domain.Organization, error) {
	query := `INSERT INTO organizations (name, slug)
		VALUES (:name, :slug) RETURNING ` + organizationColumns
	return r.queryOrganization(ctx, query, organization)
}

func (r *postgresRepository) ListByUser(ctx context.Context, userID string) ([]domain.Organization, error) {
	query := `SELECT ` + organizationColumns + `
		FROM organizations
		JOIN organization_members ON organization_members.organization_id = organizations.id
		WHERE organization_members.user_id = $1 AND organizations.deleted_at IS NULL
		ORDER BY organizations.created_at, organizations.id`

	organizations := make([]domain.Organization, 0)
	if err := r.db.SelectContext(ctx, &organizations, query, userID); err != nil {
		return nil, domain.ErrOrganizationStorageFailed
	}
	return organizations, nil
}

func (r *postgresRepository) FindByUser(ctx context.Context, organizationID, userID string) (domain.Organization, error) {
	query := `SELECT ` + organizationColumns + `
		FROM organizations
		JOIN organization_members ON organization_members.organization_id = organizations.id
		WHERE organizations.id = :organization_id
			AND organization_members.user_id = :user_id
			AND organizations.deleted_at IS NULL`
	return r.queryOrganization(ctx, query, map[string]any{
		"organization_id": organizationID,
		"user_id":         userID,
	})
}

func (r *postgresRepository) UpdateByUser(ctx context.Context, organization domain.Organization, userID string) (domain.Organization, error) {
	query := `UPDATE organizations
		SET name = :name, slug = :slug, updated_at = CURRENT_TIMESTAMP
		WHERE id = :id AND deleted_at IS NULL
			AND EXISTS (
				SELECT 1 FROM organization_members
				WHERE organization_id = :id AND user_id = :user_id
			)
		RETURNING ` + organizationColumns
	return r.queryOrganization(ctx, query, map[string]any{
		"id":      organization.ID,
		"name":    organization.Name,
		"slug":    organization.Slug,
		"user_id": userID,
	})
}

func (r *postgresRepository) DeleteByUser(ctx context.Context, organizationID, userID string) error {
	query := `UPDATE organizations
		SET deleted_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE id = :organization_id AND deleted_at IS NULL
			AND EXISTS (
				SELECT 1 FROM organization_members
				WHERE organization_id = :organization_id AND user_id = :user_id
			)`
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, args, err := executor.BindNamed(query, map[string]any{
		"organization_id": organizationID,
		"user_id":         userID,
	})
	if err != nil {
		return domain.ErrOrganizationStorageFailed
	}

	result, err := executor.ExecContext(ctx, boundQuery, args...)
	if err != nil {
		return domain.ErrOrganizationStorageFailed
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return domain.ErrOrganizationStorageFailed
	}
	if rowsAffected == 0 {
		return domain.ErrOrganizationNotFound
	}
	return nil
}

func (r *postgresRepository) queryOrganization(ctx context.Context, query string, args any) (domain.Organization, error) {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, args)
	if err != nil {
		return domain.Organization{}, domain.ErrOrganizationStorageFailed
	}

	var organization domain.Organization
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&organization); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Organization{}, domain.ErrOrganizationNotFound
		}
		return domain.Organization{}, domain.ErrOrganizationStorageFailed
	}
	return organization, nil
}
