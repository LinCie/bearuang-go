package organization

import (
	"context"
	"errors"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/organization/organization/mock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	organization := domain.Organization{Name: "Acme", Slug: "acme"}
	created := domain.Organization{ID: "org-1", Name: "Acme", Slug: "acme"}
	member := domain.OrganizationMember{OrganizationID: created.ID, UserID: "user-1"}
	repositoryErr := errors.New("organization storage failed")
	memberErr := errors.New("member storage failed")
	transactionErr := errors.New("transaction failed")

	tests := []struct {
		name      string
		setupMock func(
			mockRepo *mock.MockOrganizationRepository,
			mockMembers *mock.MockMemberService,
			mockTransactions *mock.MockTransactionManager,
		)
		wantOrganization domain.Organization
		wantErr          error
	}{
		{
			name: "creates organization and creator membership",
			setupMock: func(
				mockRepo *mock.MockOrganizationRepository,
				mockMembers *mock.MockMemberService,
				mockTransactions *mock.MockTransactionManager,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				mockRepo.EXPECT().Create(ctx, organization).Return(created, nil)
				mockMembers.EXPECT().Create(ctx, member).Return(member, nil)
			},
			wantOrganization: created,
			wantErr:          nil,
		},
		{
			name: "organization creation fails",
			setupMock: func(
				mockRepo *mock.MockOrganizationRepository,
				mockMembers *mock.MockMemberService,
				mockTransactions *mock.MockTransactionManager,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				mockRepo.EXPECT().Create(ctx, organization).Return(created, repositoryErr)
			},
			wantErr: repositoryErr,
		},
		{
			name: "creator membership creation fails",
			setupMock: func(
				mockRepo *mock.MockOrganizationRepository,
				mockMembers *mock.MockMemberService,
				mockTransactions *mock.MockTransactionManager,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				mockRepo.EXPECT().Create(ctx, organization).Return(created, nil)
				mockMembers.EXPECT().Create(ctx, member).Return(domain.OrganizationMember{}, memberErr)
			},
			wantErr: memberErr,
		},
		{
			name: "transaction fails",
			setupMock: func(
				mockRepo *mock.MockOrganizationRepository,
				mockMembers *mock.MockMemberService,
				mockTransactions *mock.MockTransactionManager,
			) {
				mockTransactions.EXPECT().InTransaction(ctx, gomock.Any()).Return(transactionErr)
			},
			wantErr: transactionErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			controller := gomock.NewController(t)
			mockRepo := mock.NewMockOrganizationRepository(controller)
			mockMembers := mock.NewMockMemberService(controller)
			mockTransactions := mock.NewMockTransactionManager(controller)
			tc.setupMock(mockRepo, mockMembers, mockTransactions)

			service := NewService(mockRepo, mockTransactions, mockMembers)

			// When
			got, err := service.Create(ctx, organization, member.UserID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantOrganization, got)
		})
	}
}

func TestService_ListByUser(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("organization storage failed")
	organizations := []domain.Organization{{ID: "org-1", Name: "Acme", Slug: "acme"}}

	tests := []struct {
		name              string
		setupMock         func(mockRepo *mock.MockOrganizationRepository)
		wantOrganizations []domain.Organization
		wantErr           error
	}{
		{
			name: "returns organizations",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().ListByUser(ctx, "user-1").Return(organizations, nil)
			},
			wantOrganizations: organizations,
			wantErr:           nil,
		},
		{
			name: "returns empty list",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().ListByUser(ctx, "user-1").Return([]domain.Organization{}, nil)
			},
			wantOrganizations: []domain.Organization{},
			wantErr:           nil,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().ListByUser(ctx, "user-1").Return(nil, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockOrganizationRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo, nil, nil)

			// When
			got, err := service.ListByUser(ctx, "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantOrganizations, got)
		})
	}
}

func TestService_FindByUser(t *testing.T) {
	ctx := context.Background()
	organization := domain.Organization{ID: "org-1", Name: "Acme", Slug: "acme"}
	storageErr := errors.New("organization storage failed")

	tests := []struct {
		name             string
		setupMock        func(mockRepo *mock.MockOrganizationRepository)
		wantOrganization domain.Organization
		wantErr          error
	}{
		{
			name: "returns organization for member",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().FindByUser(ctx, "org-1", "user-1").Return(organization, nil)
			},
			wantOrganization: organization,
			wantErr:          nil,
		},
		{
			name: "organization or membership not found",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().FindByUser(ctx, "org-1", "user-1").Return(domain.Organization{}, domain.ErrOrganizationNotFound)
			},
			wantErr: domain.ErrOrganizationNotFound,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().FindByUser(ctx, "org-1", "user-1").Return(domain.Organization{}, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockOrganizationRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo, nil, nil)

			// When
			got, err := service.FindByUser(ctx, "org-1", "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantOrganization, got)
		})
	}
}

func TestService_UpdateByUser(t *testing.T) {
	ctx := context.Background()
	organization := domain.Organization{ID: "org-1", Name: "Acme Updated", Slug: "acme"}
	storageErr := errors.New("organization storage failed")

	tests := []struct {
		name             string
		setupMock        func(mockRepo *mock.MockOrganizationRepository)
		wantOrganization domain.Organization
		wantErr          error
	}{
		{
			name: "updates organization for member",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().UpdateByUser(ctx, organization, "user-1").Return(organization, nil)
			},
			wantOrganization: organization,
			wantErr:          nil,
		},
		{
			name: "organization or membership not found",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().UpdateByUser(ctx, organization, "user-1").Return(domain.Organization{}, domain.ErrOrganizationNotFound)
			},
			wantErr: domain.ErrOrganizationNotFound,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().UpdateByUser(ctx, organization, "user-1").Return(domain.Organization{}, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockOrganizationRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo, nil, nil)

			// When
			got, err := service.UpdateByUser(ctx, organization, "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantOrganization, got)
		})
	}
}

func TestService_DeleteByUser(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("organization storage failed")

	tests := []struct {
		name      string
		setupMock func(mockRepo *mock.MockOrganizationRepository)
		wantErr   error
	}{
		{
			name: "deletes organization for member",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().DeleteByUser(ctx, "org-1", "user-1").Return(nil)
			},
			wantErr: nil,
		},
		{
			name: "organization or membership not found",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().DeleteByUser(ctx, "org-1", "user-1").Return(domain.ErrOrganizationNotFound)
			},
			wantErr: domain.ErrOrganizationNotFound,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockOrganizationRepository) {
				mockRepo.EXPECT().DeleteByUser(ctx, "org-1", "user-1").Return(storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockOrganizationRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo, nil, nil)

			// When
			err := service.DeleteByUser(ctx, "org-1", "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}
