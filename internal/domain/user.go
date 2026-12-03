package domain

import (
	"errors"
	"time"
)

type User struct {
	ID           string `db:"id"`
	DisplayName  string `db:"display_name"`
	Email        string `db:"email"`
	PasswordHash string `db:"password_hash"`

	CreatedAt time.Time  `db:"created_at"`
	UpdatedAt time.Time  `db:"updated_at"`
	DeletedAt *time.Time `db:"deleted_at"`
}

var (
	ErrUserNotFound      = errors.New("user not found")
	ErrUserStorageFailed = errors.New("user storage operation failed")
)
