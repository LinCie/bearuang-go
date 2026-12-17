package testutil

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"bearuang/internal/platform/database"

	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const postgresImage = "docker.io/library/postgres:18-alpine"

func CountRows(t *testing.T, db *sqlx.DB, query string, args ...any) int {
	t.Helper()

	var count int
	require.NoError(t, db.Get(&count, query, args...))
	return count
}

func NewTestDB(t *testing.T) *sqlx.DB {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	container, err := postgres.Run(
		ctx,
		postgresImage,
		postgres.WithDatabase("bearuang_test"),
		postgres.WithUsername("bearuang"),
		postgres.WithPassword("bearuang"),
		postgres.BasicWaitStrategies(),
	)
	require.NoError(t, err)
	testcontainers.CleanupContainer(t, container)

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	db, err := database.NewPostgresDB(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	require.NoError(t, goose.SetDialect("postgres"))
	require.NoError(t, goose.UpContext(ctx, db.DB, migrationsDir(t)))

	return db
}

func migrationsDir(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok, "resolve testutil file path")

	return filepath.Join(filepath.Dir(file), "..", "..", "migrations")
}
