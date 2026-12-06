package domain

import "errors"

type PrincipalKind string

const (
	PrincipalKindUser   PrincipalKind = "user"
	PrincipalKindAPIKey PrincipalKind = "api_key"
)

type Principal struct {
	ID   string        `db:"id"`
	Kind PrincipalKind `db:"kind"`
}

func (p Principal) IsValid() bool {
	return p.ID != "" && p.Kind != ""
}

func (p Principal) IsUser() bool {
	return p.Kind == PrincipalKindUser
}

var ErrPrincipalStorageFailed = errors.New("principal storage operation failed")
