package variant

import (
	"github.com/jmoiron/sqlx"

	"bearuang/internal/platform/randomsuffix"
)

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, transactions transactionManager, auditLogs auditLogger) *Module {
	repository := NewRepository(db)
	service := NewService(repository, transactions, randomsuffix.Generator{}, auditLogs)
	handler := NewHandler(service)
	return &Module{
		Handler: handler,
		Service: service,
	}
}
