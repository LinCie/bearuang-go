package product

import (
	"github.com/jmoiron/sqlx"
)

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, variants variantService, transactions transactionManager) *Module {
	repository := NewRepository(db)
	service := NewService(repository, variants, transactions)
	return &Module{
		Handler: NewHandler(service),
		Service: service,
	}
}
