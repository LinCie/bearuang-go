package principal

import (
	"context"

	"bearuang/internal/platform/database"
	"bearuang/internal/domain"

	"github.com/jmoiron/sqlx"
)

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, kind domain.PrincipalKind) (domain.Principal, error) {
	var principal domain.Principal
	err := database.ExecutorFor(ctx, r.db).QueryRowxContext(ctx,
		`INSERT INTO principals (kind) VALUES ($1) RETURNING id, kind`, kind).StructScan(&principal)
	if err != nil {
		return domain.Principal{}, domain.ErrPrincipalStorageFailed
	}
	return principal, nil
}
