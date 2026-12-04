package member

import (
	"context"
	"errors"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/organization/member/mock"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestService_Create(t *testing.T) {
	ctx := context.Background()
	member := domain.OrganizationMember{OrganizationID: "org-1", UserID: "user-1"}
	created := member
	storageErr := errors.New("member storage failed")

	for _, tt := range []struct {
		name          string
		result        domain.OrganizationMember
		repositoryErr error
		want          domain.OrganizationMember
		wantErr       error
	}{
		{name: "creates member", result: created, want: created},
		{name: "storage failure", repositoryErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := mock.NewMockRepository(gomock.NewController(t))
			repository.EXPECT().Create(ctx, member).Return(tt.result, tt.repositoryErr)

			got, err := NewService(repository).Create(ctx, member)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.OrganizationMember{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestService_Find(t *testing.T) {
	ctx := context.Background()
	member := domain.OrganizationMember{OrganizationID: "org-1", UserID: "user-1"}
	storageErr := errors.New("member storage failed")

	for _, tt := range []struct {
		name          string
		result        domain.OrganizationMember
		repositoryErr error
		want          domain.OrganizationMember
		wantErr       error
	}{
		{name: "finds member", result: member, want: member},
		{name: "member not found", repositoryErr: domain.ErrOrganizationMemberNotFound, wantErr: domain.ErrOrganizationMemberNotFound},
		{name: "storage failure", repositoryErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := mock.NewMockRepository(gomock.NewController(t))
			repository.EXPECT().Find(ctx, member.OrganizationID, member.UserID).Return(tt.result, tt.repositoryErr)

			got, err := NewService(repository).Find(ctx, member.OrganizationID, member.UserID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.OrganizationMember{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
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

	for _, tt := range []struct {
		name          string
		result        []domain.OrganizationMember
		repositoryErr error
		want          []domain.OrganizationMember
		wantErr       error
	}{
		{name: "returns members", result: members, want: members},
		{name: "returns empty list", result: []domain.OrganizationMember{}, want: []domain.OrganizationMember{}},
		{name: "storage failure", repositoryErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := mock.NewMockRepository(gomock.NewController(t))
			repository.EXPECT().ListByOrganization(ctx, "org-1").Return(tt.result, tt.repositoryErr)

			got, err := NewService(repository).ListByOrganization(ctx, "org-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestService_Delete(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("member storage failed")

	for _, tt := range []struct {
		name          string
		repositoryErr error
		wantErr       error
	}{
		{name: "deletes member"},
		{name: "member not found", repositoryErr: domain.ErrOrganizationMemberNotFound, wantErr: domain.ErrOrganizationMemberNotFound},
		{name: "storage failure", repositoryErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := mock.NewMockRepository(gomock.NewController(t))
			repository.EXPECT().Delete(ctx, "org-1", "user-1").Return(tt.repositoryErr)

			err := NewService(repository).Delete(ctx, "org-1", "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
