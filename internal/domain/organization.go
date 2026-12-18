package domain

import (
	"errors"
	"time"
)

type Organization struct {
	ID        string     `db:"id"`
	Name      string     `db:"name"`
	Slug      string     `db:"slug"`
	CreatedAt time.Time  `db:"created_at"`
	UpdatedAt time.Time  `db:"updated_at"`
	DeletedAt *time.Time `db:"deleted_at"`
}

type OrganizationMember struct {
	OrganizationID string `db:"organization_id"`
	UserID         string `db:"user_id"`
}

var (
	ErrOrganizationNotFound            = errors.New("organization not found")
	ErrOrganizationStorageFailed       = errors.New("organization storage operation failed")
	ErrOrganizationMemberNotFound      = errors.New("organization member not found")
	ErrOrganizationMemberStorageFailed = errors.New("organization member storage operation failed")
)
