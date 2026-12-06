package auditlog

import (
	"context"
	"strings"

	"bearuang/internal/domain"
)

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=service.go -destination=mock/dependencies.go -package=mock -mock_names=repository=MockAuditLogRepository

type repository interface {
	Create(ctx context.Context, log domain.AuditLog) (domain.AuditLog, error)
}

type service struct {
	repository repository
}

func NewService(repository repository) *service {
	return &service{repository: repository}
}

func (s *service) Record(ctx context.Context, actorID string, module domain.AuditModule, action domain.AuditAction, entityID string) (domain.AuditLog, error) {
	if strings.TrimSpace(actorID) == "" ||
		strings.TrimSpace(string(module)) == "" ||
		strings.TrimSpace(string(action)) == "" ||
		strings.TrimSpace(entityID) == "" {
		return domain.AuditLog{}, domain.ErrAuditLogInvalidInput
	}
	return s.repository.Create(ctx, domain.AuditLog{
		ActorID:  actorID,
		Module:   module,
		Action:   action,
		EntityID: entityID,
	})
}
