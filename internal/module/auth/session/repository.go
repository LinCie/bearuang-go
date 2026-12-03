package session

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"time"

	"bearuang/internal/domain"

	"github.com/jmoiron/sqlx"
)

const sessionColumns = `
	id,
	user_id,
	token_hash,
	created_at,
	idle_expires_at,
	absolute_expires_at,
	revoked_at`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, session domain.Session) (domain.Session, error) {
	if len(session.TokenHash) != sha256.Size {
		return domain.Session{}, domain.ErrSessionTokenHashInvalid
	}

	query := `
		INSERT INTO sessions (
			user_id,
			token_hash,
			created_at,
			idle_expires_at,
			absolute_expires_at
		) VALUES (
			:user_id,
			:token_hash,
			:created_at,
			:idle_expires_at,
			:absolute_expires_at
		)
		RETURNING ` + sessionColumns

	return r.querySession(ctx, query, session)
}

func (r *postgresRepository) FindByHash(ctx context.Context, hash [32]byte) (domain.Session, error) {
	query := `SELECT ` + sessionColumns + ` FROM sessions WHERE token_hash = :token_hash`
	return r.querySession(ctx, query, map[string]any{"token_hash": hash[:]})
}

func (r *postgresRepository) UpdateIdle(
	ctx context.Context,
	id string,
	idleExpiresAt time.Time,
) (domain.Session, error) {
	query := `
		UPDATE sessions
		SET idle_expires_at = LEAST(
			GREATEST(idle_expires_at, :idle_expires_at),
			absolute_expires_at
		)
		WHERE id = :id
			AND revoked_at IS NULL
			AND idle_expires_at > CURRENT_TIMESTAMP
			AND absolute_expires_at > CURRENT_TIMESTAMP
		RETURNING ` + sessionColumns

	return r.querySession(ctx, query, map[string]any{
		"id":              id,
		"idle_expires_at": idleExpiresAt,
	})
}

func (r *postgresRepository) Revoke(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE sessions SET revoked_at = CURRENT_TIMESTAMP WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return domain.ErrSessionStorageFailed
	}
	return nil
}

func (r *postgresRepository) querySession(ctx context.Context, query string, args any) (domain.Session, error) {
	boundQuery, boundArgs, err := r.db.BindNamed(query, args)
	if err != nil {
		return domain.Session{}, domain.ErrSessionStorageFailed
	}
	return r.scanSession(r.db.QueryRowxContext(ctx, boundQuery, boundArgs...))
}

func (r *postgresRepository) scanSession(row *sqlx.Row) (domain.Session, error) {
	var session domain.Session
	if err := row.StructScan(&session); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Session{}, domain.ErrSessionNotFound
		}
		return domain.Session{}, domain.ErrSessionStorageFailed
	}
	if len(session.TokenHash) != sha256.Size {
		return domain.Session{}, domain.ErrSessionTokenHashInvalid
	}
	return session, nil
}
