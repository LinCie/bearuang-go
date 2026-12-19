package warehouse

import "github.com/jmoiron/sqlx"

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, transactions transactionManager, auditLogs auditLogger) *Module {
	repository := NewRepository(db)
	service := NewService(repository, transactions, auditLogs)
	return &Module{Handler: NewHandler(service), Service: service}
}
