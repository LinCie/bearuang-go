package randomsuffix

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

type Generator struct{}

func (Generator) Next() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d", n.Int64()+100000), nil
}
