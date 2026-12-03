package user

import "github.com/jmoiron/sqlx"

type Module struct {
	Service *service
}

func NewModule(db *sqlx.DB, principals principalService, transactions transactionManager) *Module {
	repository := NewRepository(db)
	service := NewService(repository, principals, transactions)
	return &Module{Service: service}
}
