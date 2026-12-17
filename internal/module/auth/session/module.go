package session

import (
	"bearuang/internal/platform/clock"

	"github.com/jmoiron/sqlx"
)

type Module struct {
	Service *service
}

func NewModule(db *sqlx.DB, clock clock.Clock) *Module {
	repository := NewRepository(db)
	service := NewService(repository, clock)
	return &Module{
		Service: service,
	}
}
