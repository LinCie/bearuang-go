package testutil

import (
	"net/http/httptest"
	"testing"

	"bearuang/internal/router"

	"github.com/jmoiron/sqlx"
)

func NewTestServer(t *testing.T) (*httptest.Server, *sqlx.DB) {
	t.Helper()

	db := NewTestDB(t)
	return NewTestServerWithDB(t, db), db
}

func NewTestServerWithDB(t *testing.T, db *sqlx.DB) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(router.NewRouter(db))
	t.Cleanup(server.Close)

	return server
}
