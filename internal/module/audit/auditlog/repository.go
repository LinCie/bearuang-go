package auditlog

import (
	"context"

	"bearuang/internal/platform/database"
	"bearuang/internal/domain"

	"github.com/jmoiron/sqlx"
)

const auditLogColumns = `id, actor_id, module, action, entity_id, created_at`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, log domain.AuditLog) (domain.AuditLog, error) {
	query := `INSERT INTO audit_logs (actor_id, module, action, entity_id)
		VALUES (:actor_id, :module, :action, :entity_id)
		RETURNING ` + auditLogColumns

	executor := database.ExecutorFor(ctx, r.db)
	boundQuery, boundArgs, err := executor.BindNamed(query, log)
	if err != nil {
		return domain.AuditLog{}, domain.ErrAuditLogStorageFailed
	}

	var created domain.AuditLog
	if err := executor.QueryRowxContext(ctx, boundQuery, boundArgs...).StructScan(&created); err != nil {
		return domain.AuditLog{}, domain.ErrAuditLogStorageFailed
	}
	return created, nil
}
