package user

import "github.com/jmoiron/sqlx"

type Module struct {
	Service *service
}

func NewModule(db *sqlx.DB, transactions transactionManager, principals principalService) *Module {
	repository := NewRepository(db)
	service := NewService(repository, transactions, principals)
	return &Module{Service: service}
}
