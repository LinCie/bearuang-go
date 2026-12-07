package organization

import (
	"github.com/jmoiron/sqlx"
)

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, transactions transactionManager, members memberService) *Module {
	repository := NewRepository(db)
	service := NewService(repository, transactions, members)
	handler := NewHandler(service)
	return &Module{
		Handler: handler,
		Service: service,
	}
}
