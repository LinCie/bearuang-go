package auditlog

import (
	"context"
	"errors"
	"testing"
	"time"

	"bearuang/internal/domain"
	"bearuang/internal/module/audit/auditlog/mock"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Record(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	storageErr := errors.New("audit log storage failed")

	for _, tt := range []struct {
		name        string
		actorID     string
		module      domain.AuditModule
		action      domain.AuditAction
		entityID    string
		callRepo    bool
		expectedArg domain.AuditLog
		repoResult  domain.AuditLog
		repoErr     error
		wantErr     error
	}{
		{
			name:     "records product audit log",
			actorID:  "user-1",
			module:   domain.AuditModuleCatalogueProduct,
			action:   domain.AuditActionCreate,
			entityID: "prod-1",
			callRepo: true,
			expectedArg: domain.AuditLog{
				ActorID:  "user-1",
				Module:   domain.AuditModuleCatalogueProduct,
				Action:   domain.AuditActionCreate,
				EntityID: "prod-1",
			},
			repoResult: domain.AuditLog{
				ID:        "log-1",
				ActorID:   "user-1",
				Module:    domain.AuditModuleCatalogueProduct,
				Action:    domain.AuditActionCreate,
				EntityID:  "prod-1",
				CreatedAt: now,
			},
		},
		{
			name:     "records variant audit log",
			actorID:  "api-key-1",
			module:   domain.AuditModuleCatalogueVariant,
			action:   domain.AuditActionSoftDelete,
			entityID: "var-1",
			callRepo: true,
			expectedArg: domain.AuditLog{
				ActorID:  "api-key-1",
				Module:   domain.AuditModuleCatalogueVariant,
				Action:   domain.AuditActionSoftDelete,
				EntityID: "var-1",
			},
			repoResult: domain.AuditLog{
				ID:        "log-2",
				ActorID:   "api-key-1",
				Module:    domain.AuditModuleCatalogueVariant,
				Action:    domain.AuditActionSoftDelete,
				EntityID:  "var-1",
				CreatedAt: now,
			},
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
			callRepo: true,
			expectedArg: domain.AuditLog{
				ActorID:  "user-1",
				Module:   domain.AuditModuleCatalogueProduct,
				Action:   domain.AuditActionUpdate,
				EntityID: "prod-1",
			},
			repoErr: storageErr,
			wantErr: storageErr,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockAuditLogRepository(gomock.NewController(t))
			if tt.callRepo {
				repo.EXPECT().Create(ctx, tt.expectedArg).Return(tt.repoResult, tt.repoErr)
			}

			got, err := NewService(repo).Record(ctx, tt.actorID, tt.module, tt.action, tt.entityID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.AuditLog{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.repoResult, got)
		})
	}
}
