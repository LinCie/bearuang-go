package member

import (
	"context"
	"errors"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/organization/member/mock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	member := domain.OrganizationMember{OrganizationID: "org-1", UserID: "user-1"}
	created := member
	storageErr := errors.New("member storage failed")

	tests := []struct {
		name       string
		setupMock  func(mockRepo *mock.MockRepository)
		wantMember domain.OrganizationMember
		wantErr    error
	}{
		{
			name: "creates member",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Create(ctx, member).Return(created, nil)
			},
			wantMember: created,
			wantErr:    nil,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Create(ctx, member).Return(domain.OrganizationMember{}, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo)

			// When
			got, err := service.Create(ctx, member)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantMember, got)
		})
	}
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	member := domain.OrganizationMember{OrganizationID: "org-1", UserID: "user-1"}
	storageErr := errors.New("member storage failed")

	tests := []struct {
		name       string
		setupMock  func(mockRepo *mock.MockRepository)
		wantMember domain.OrganizationMember
		wantErr    error
	}{
		{
			name: "finds member",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Find(ctx, member.OrganizationID, member.UserID).Return(member, nil)
			},
			wantMember: member,
			wantErr:    nil,
		},
		{
			name: "member not found",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Find(ctx, member.OrganizationID, member.UserID).Return(domain.OrganizationMember{}, domain.ErrOrganizationMemberNotFound)
			},
			wantErr: domain.ErrOrganizationMemberNotFound,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Find(ctx, member.OrganizationID, member.UserID).Return(domain.OrganizationMember{}, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo)

			// When
			got, err := service.Find(ctx, member.OrganizationID, member.UserID)

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantMember, got)
		})
	}
}

func TestService_ListByOrganization(t *testing.T) {
	ctx := context.Background()
	members := []domain.OrganizationMember{
		{OrganizationID: "org-1", UserID: "user-1"},
		{OrganizationID: "org-1", UserID: "user-2"},
	}
	storageErr := errors.New("member storage failed")

	tests := []struct {
		name        string
		setupMock   func(mockRepo *mock.MockRepository)
		wantMembers []domain.OrganizationMember
		wantErr     error
	}{
		{
			name: "returns members",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().ListByOrganization(ctx, "org-1").Return(members, nil)
			},
			wantMembers: members,
			wantErr:     nil,
		},
		{
			name: "returns empty list",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().ListByOrganization(ctx, "org-1").Return([]domain.OrganizationMember{}, nil)
			},
			wantMembers: []domain.OrganizationMember{},
			wantErr:     nil,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().ListByOrganization(ctx, "org-1").Return(nil, storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo)

			// When
			got, err := service.ListByOrganization(ctx, "org-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantMembers, got)
		})
	}
}

func TestService_Delete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("member storage failed")

	tests := []struct {
		name      string
		setupMock func(mockRepo *mock.MockRepository)
		wantErr   error
	}{
		{
			name: "deletes member",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Delete(ctx, "org-1", "user-1").Return(nil)
			},
			wantErr: nil,
		},
		{
			name: "member not found",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Delete(ctx, "org-1", "user-1").Return(domain.ErrOrganizationMemberNotFound)
			},
			wantErr: domain.ErrOrganizationMemberNotFound,
		},
		{
			name: "storage failure",
			setupMock: func(mockRepo *mock.MockRepository) {
				mockRepo.EXPECT().Delete(ctx, "org-1", "user-1").Return(storageErr)
			},
			wantErr: storageErr,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Given
			mockRepo := mock.NewMockRepository(gomock.NewController(t))
			tc.setupMock(mockRepo)

			service := NewService(mockRepo)

			// When
			err := service.Delete(ctx, "org-1", "user-1")

			// Then
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}
