package domain

import (
	"errors"
	"time"
)

type Session struct {
	ID        string `db:"id"`
	UserID    string `db:"user_id"`
	TokenHash []byte `db:"token_hash"`

	CreatedAt         time.Time  `db:"created_at"`
	IdleExpiresAt     time.Time  `db:"idle_expires_at"`
	AbsoluteExpiresAt time.Time  `db:"absolute_expires_at"`
	RevokedAt         *time.Time `db:"revoked_at"`
}

func (s Session) IsExpired(now time.Time) bool {
	return !now.Before(s.IdleExpiresAt) ||
		!now.Before(s.AbsoluteExpiresAt)
}

func (s Session) IsRevoked() bool {
	return s.RevokedAt != nil
}

func (s Session) IsValid(now time.Time) bool {
	return !s.IsRevoked() && !s.IsExpired(now)
}

var (
	ErrSessionNotFound             = errors.New("session not found")
	ErrSessionInvalid              = errors.New("session invalid")
	ErrSessionTokenHashInvalid     = errors.New("session token hash must be exactly 32 bytes")
	ErrSessionTokenFailsToGenerate = errors.New("session token generation fail")

	ErrSessionRepositoryRequired = errors.New("session repository is required")
	ErrSessionIdleTimeoutInvalid = errors.New("session idle timeout must be positive")
	ErrSessionStorageFailed      = errors.New("session storage operation failed")
)
