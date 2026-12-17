package member

import (
	"context"
	"database/sql"
	"errors"

	"bearuang/internal/platform/database"
	"bearuang/internal/domain"

	"github.com/jmoiron/sqlx"
)

const memberColumns = `organization_id, user_id`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, member domain.OrganizationMember) (domain.OrganizationMember, error) {
	query := `INSERT INTO organization_members (organization_id, user_id)
		VALUES (:organization_id, :user_id) RETURNING ` + memberColumns
	return r.queryMember(ctx, query, member)
}

func (r *postgresRepository) Find(ctx context.Context, organizationID, userID string) (domain.OrganizationMember, error) {
	query := `SELECT ` + memberColumns + ` FROM organization_members
		WHERE organization_id = :organization_id AND user_id = :user_id`
	return r.queryMember(ctx, query, map[string]any{
		"organization_id": organizationID,
		"user_id":         userID,
	})
}

func (r *postgresRepository) ListByOrganization(ctx context.Context, organizationID string) ([]domain.OrganizationMember, error) {
	query := `SELECT ` + memberColumns + ` FROM organization_members
		WHERE organization_id = $1 ORDER BY user_id`

	members := make([]domain.OrganizationMember, 0)
	if err := r.db.SelectContext(ctx, &members, query, organizationID); err != nil {
		return nil, domain.ErrOrganizationMemberStorageFailed
	}
	return members, nil
}

func (r *postgresRepository) Delete(ctx context.Context, organizationID, userID string) error {
	query := `DELETE FROM organization_members
		WHERE organization_id = :organization_id AND user_id = :user_id`
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, args, err := executor.BindNamed(query, map[string]any{
		"organization_id": organizationID,
		"user_id":         userID,
	})
	if err != nil {
		return domain.ErrOrganizationMemberStorageFailed
	}

	result, err := executor.ExecContext(ctx, boundQuery, args...)
	if err != nil {
		return domain.ErrOrganizationMemberStorageFailed
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return domain.ErrOrganizationMemberStorageFailed
	}
	if rowsAffected == 0 {
		return domain.ErrOrganizationMemberNotFound
	}
	return nil
}

func (r *postgresRepository) queryMember(ctx context.Context, query string, args any) (domain.OrganizationMember, error) {
	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, args)
	if err != nil {
		return domain.OrganizationMember{}, domain.ErrOrganizationMemberStorageFailed
	}

	var member domain.OrganizationMember
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&member); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.OrganizationMember{}, domain.ErrOrganizationMemberNotFound
		}
		return domain.OrganizationMember{}, domain.ErrOrganizationMemberStorageFailed
	}
	return member, nil
}
