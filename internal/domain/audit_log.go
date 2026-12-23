package domain

import (
	"errors"
	"time"
)

type AuditModule string

const (
	AuditModuleCatalogueProduct       AuditModule = "catalogue.product"
	AuditModuleCatalogueCategory      AuditModule = "catalogue.category"
	AuditModuleCatalogueVariant       AuditModule = "catalogue.variant"
	AuditModuleInventoryStockMovement AuditModule = "inventory.stock_movement"
	AuditModuleInventoryWarehouse     AuditModule = "inventory.warehouse"
)

type AuditAction string

const (
	AuditActionCreate          AuditAction = "create"
	AuditActionUpdate          AuditAction = "update"
	AuditActionSoftDelete      AuditAction = "soft_delete"
	AuditActionPermanentDelete AuditAction = "permanent_delete"
)

type AuditLog struct {
	ID        string      `db:"id"`
	ActorID   string      `db:"actor_id"`
	Module    AuditModule `db:"module"`
	Action    AuditAction `db:"action"`
	EntityID  string      `db:"entity_id"`
	CreatedAt time.Time   `db:"created_at"`
}

var (
	ErrAuditLogInvalidInput  = errors.New("audit log actor, module, action, and entity id are required")
	ErrAuditLogStorageFailed = errors.New("audit log storage operation failed")
)
