package principal

import "github.com/jmoiron/sqlx"

type Module struct {
	Service *service
}

func NewModule(db *sqlx.DB) *Module {
	return &Module{Service: NewService(NewRepository(db))}
}
