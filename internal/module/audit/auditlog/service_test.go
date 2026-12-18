package auditlog

import (
	"context"
	"errors"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/audit/auditlog/mock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Record(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	storageErr := errors.New("audit log storage failed")

	productLog := domain.AuditLog{
		ActorID:   "user-1",
		Module:    domain.AuditModuleCatalogueProduct,
		Action:    domain.AuditActionCreate,
		EntityID:  "prod-1",
		ID:        "log-1",
		CreatedAt: now,
	}
	variantLog := domain.AuditLog{
		ActorID:   "api-key-1",
		Module:    domain.AuditModuleCatalogueVariant,
		Action:    domain.AuditActionSoftDelete,
		EntityID:  "var-1",
		ID:        "log-2",
		CreatedAt: now,
	}

	tests := []struct {
		name         string
		actorID      string
		module       domain.AuditModule
		action       domain.AuditAction
		entityID     string
		setupMock    func(mockRepo *mock.MockAuditLogRepository)
		wantAuditLog domain.AuditLog
		wantErr      error
	}{
		{
			name:     "records product audit log",
			actorID:  "user-1",
			module:   domain.AuditModuleCatalogueProduct,
			action:   domain.AuditActionCreate,
			entityID: "prod-1",
			setupMock: func(mockRepo *mock.MockAuditLogRepository) {
				mockRepo.EXPECT().Create(ctx, domain.AuditLog{
					ActorID:  "user-1",
					Module:   domain.AuditModuleCatalogueProduct,
					Action:   domain.AuditActionCreate,
					EntityID: "prod-1",
				}).Return(productLog, nil)
			},
			wantAuditLog: productLog,
			wantErr:      nil,
		},
		{
			name:     "records variant audit log",
			actorID:  "api-key-1",
			module:   domain.AuditModuleCatalogueVariant,
			action:   domain.AuditActionSoftDelete,
			entityID: "var-1",
			setupMock: func(mockRepo *mock.MockAuditLogRepository) {
				mockRepo.EXPECT().Create(ctx, domain.AuditLog{
					ActorID:  "api-key-1",
					Module:   domain.AuditModuleCatalogueVariant,
					Action:   domain.AuditActionSoftDelete,
					EntityID: "var-1",
				}).Return(variantLog, nil)
			},
			wantAuditLog: variantLog,
			wantErr:      nil,
		},
		{
			name:     "rejects empty actor id",
			actorID:  "",
			module:   domain.AuditModuleCatalogueProduct,
			action:   domain.AuditActionCreate,
			entityID: "prod-1",
			wantErr:  domain.ErrAuditLogInvalidInput,
		},
		{
			name:     "rejects whitespace actor id",
			actorID:  "   ",
			module:   domain.AuditModuleCatalogueProduct,
			action:   domain.AuditActionCreate,
			entityID: "prod-1",
			wantErr:  domain.ErrAuditLogInvalidInput,
		},
		{
			name:     "rejects empty module",
			actorID:  "user-1",
			module:   "",
			action:   domain.AuditActionCreate,
			entityID: "prod-1",
			wantErr:  domain.ErrAuditLogInvalidInput,
		},
		{
			name:     "rejects whitespace module",
			actorID:  "user-1",
			module:   domain.AuditModule("   "),
			action:   domain.AuditActionCreate,
			entityID: "prod-1",
			wantErr:  domain.ErrAuditLogInvalidInput,
		},
		{
			name:     "rejects empty action",
			actorID:  "user-1",
			module:   domain.AuditModuleCatalogueProduct,
			action:   "",
			entityID: "prod-1",
			wantErr:  domain.ErrAuditLogInvalidInput,
		},
		{
			name:     "rejects whitespace action",
			actorID:  "user-1",
			module:   domain.AuditModuleCatalogueProduct,
			action:   domain.AuditAction("   "),
			entityID: "prod-1",
			wantErr:  domain.ErrAuditLogInvalidInput,
		},
		{
			name:     "rejects empty entity id",
			actorID:  "user-1",
			module:   domain.AuditModuleCatalogueProduct,
			action:   domain.AuditActionCreate,
			entityID: "",
			wantErr:  domain.ErrAuditLogInvalidInput,
		},
		{
			name:     "rejects whitespace entity id",
			actorID:  "user-1",
			module:   domain.AuditModuleCatalogueProduct,
			action:   domain.AuditActionCreate,
			entityID: "   ",
			wantErr:  domain.ErrAuditLogInvalidInput,
		},
		{
			name:     "propagates repository storage error",
			actorID:  "user-1",
			module:   domain.AuditModuleCatalogueProduct,
			action:   domain.AuditActionUpdate,
			entityID: "prod-1",
			setupMock: func(mockRepo *mock.MockAuditLogRepository) {
				mockRepo.EXPECT().Create(ctx, domain.AuditLog{
					ActorID:  "user-1",
					Module:   domain.AuditModuleCatalogueProduct,
					Action:   domain.AuditActionUpdate,
					EntityID: "prod-1",
				}).Return(domain.AuditLog{}, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockAuditLogRepository(gomock.NewController(t))
			if tc.setupMock != nil {
				tc.setupMock(mockRepo)
			}

			service := NewService(mockRepo)

			// When
			got, err := service.Record(ctx, tc.actorID, tc.module, tc.action, tc.entityID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantAuditLog, got)
		})
	}
}
