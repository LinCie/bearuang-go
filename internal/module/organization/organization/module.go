package organization

import (
	"github.com/jmoiron/sqlx"
)

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, members memberService, transactions transactionManager) *Module {
	repository := NewRepository(db)
	service := NewService(repository, members, transactions)
	return &Module{
		Handler: NewHandler(service),
		Service: service,
	}
}
