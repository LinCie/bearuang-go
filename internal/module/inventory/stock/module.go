package stock

import "github.com/jmoiron/sqlx"

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, transactions transactionManager, auditLogs auditLogger) *Module {
	repo := NewRepository(db)
	service := NewService(repo, transactions, auditLogs)
	return &Module{Handler: NewHandler(service), Service: service}
}
