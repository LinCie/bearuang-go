package auditlog

import (
	"github.com/jmoiron/sqlx"
)

type Module struct {
	Service *service
}

func NewModule(db *sqlx.DB) *Module {
	repository := NewRepository(db)
	service := NewService(repository)
	return &Module{
		Service: service,
	}
}
