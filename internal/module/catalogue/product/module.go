package product

import (
	"github.com/jmoiron/sqlx"
)

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, transactions transactionManager, variants variantService, auditLogs auditLogger) *Module {
	repository := NewRepository(db)
	service := NewService(repository, transactions, variants, auditLogs)
	handler := NewHandler(service)
	return &Module{
		Handler: handler,
		Service: service,
	}
}
