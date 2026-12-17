package user

import (
	"context"
	"database/sql"
	"errors"

	"bearuang/internal/platform/database"
	"bearuang/internal/domain"

	"github.com/jmoiron/sqlx"
)

const userColumns = `id, display_name, email, password_hash, created_at, updated_at, deleted_at`

type postgresRepository struct {
	db *sqlx.DB
}

func NewRepository(db *sqlx.DB) *postgresRepository {
	return &postgresRepository{db: db}
}

func (r *postgresRepository) Create(ctx context.Context, user domain.User) (domain.User, error) {
	query := `INSERT INTO users (id, display_name, email, password_hash)
		VALUES (:id, :display_name, :email, :password_hash) RETURNING ` + userColumns
	return r.queryUser(ctx, query, user)
}

func (r *postgresRepository) Find(ctx context.Context, id string) (domain.User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE id = :id AND deleted_at IS NULL`
	return r.queryUser(ctx, query, map[string]any{"id": id})
}

func (r *postgresRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE email = :email AND deleted_at IS NULL`
	return r.queryUser(ctx, query, map[string]any{"email": email})
}

func (r *postgresRepository) queryUser(ctx context.Context, query string, args any) (domain.User, error) {
	executor := database.ExecutorFor(ctx, r.db)
	query, boundArgs, err := executor.BindNamed(query, args)
	if err != nil {
		return domain.User{}, domain.ErrUserStorageFailed
	}
	var user domain.User
	if err := executor.QueryRowxContext(ctx, query, boundArgs...).StructScan(&user); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.User{}, domain.ErrUserNotFound
		}
		return domain.User{}, domain.ErrUserStorageFailed
	}
	return user, nil
}
