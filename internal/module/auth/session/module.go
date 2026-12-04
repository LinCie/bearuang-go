package session

import (
	"bearuang/internal/clock"

	"github.com/jmoiron/sqlx"
)

type Module struct {
	Service *service
}

func NewModule(db *sqlx.DB, clock clock.Clock) *Module {
	return &Module{Service: NewService(NewRepository(db), clock)}
}
