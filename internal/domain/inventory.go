package domain

import (
	"errors"
	"time"
)

type Warehouse struct {
	ID             string     `db:"id"`
	OrganizationID string     `db:"organization_id"`
	Name           string     `db:"name"`
	CreatedAt      time.Time  `db:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at"`
	DeletedAt      *time.Time `db:"deleted_at"`
}

var (
	ErrWarehouseNotFound       = errors.New("warehouse not found")
	ErrWarehouseInvalidInput   = errors.New("warehouse name is required")
	ErrWarehouseInvalidID      = errors.New("warehouse id must be a valid UUID")
	ErrWarehouseNotSoftDeleted = errors.New("warehouse must be soft deleted before permanent deletion")
	ErrWarehouseStorageFailed  = errors.New("warehouse storage operation failed")
)
