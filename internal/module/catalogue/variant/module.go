package variant

import (
	"crypto/rand"
	"fmt"
	"math/big"

	"github.com/jmoiron/sqlx"
)

type Module struct {
	Handler *handler
	Service *service
}

func NewModule(db *sqlx.DB, transactions transactionManager, auditLogs auditLogger) *Module {
	repository := NewRepository(db)
	service := NewService(repository, transactions, cryptoRandomSuffixGenerator{}, auditLogs)
	handler := NewHandler(service)
	return &Module{
		Handler: handler,
		Service: service,
	}
}

type cryptoRandomSuffixGenerator struct{}

func (cryptoRandomSuffixGenerator) Next() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d", n.Int64()+100000), nil
}
