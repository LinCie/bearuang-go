package session

import "time"

const (
	IdleTTL     time.Duration = 8 * time.Hour
	AbsoluteTTL time.Duration = 30 * 24 * time.Hour
)
