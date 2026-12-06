package auditlog

import (
	"github.com/jmoiron/sqlx"
)

type Module struct {
	Service *service
}

func NewModule(db *sqlx.DB) *Module {
	repository := NewRepository(db)
	return &Module{
		Service: NewService(repository),
	}
}
