package product

import (
	"github.com/jmoiron/sqlx"
)

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, variants variantService, transactions transactionManager, auditLogs auditLogger) *Module {
	repository := NewRepository(db)
	service := NewService(repository, variants, transactions, auditLogs)
	return &Module{
		Handler: NewHandler(service),
		Service: service,
	}
}
