package domain

import "errors"

type PrincipalKind string

const PrincipalKindUser PrincipalKind = "user"

type Principal struct {
	ID   string        `db:"id"`
	Kind PrincipalKind `db:"kind"`
}

func (p Principal) IsValid() bool {
	return p.ID != "" && p.Kind == PrincipalKindUser
}

func (p Principal) IsUser() bool {
	return p.Kind == PrincipalKindUser
}

var ErrPrincipalStorageFailed = errors.New("principal storage operation failed")
