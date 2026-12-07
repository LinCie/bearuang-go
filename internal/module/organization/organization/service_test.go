package organization

import (
	"context"
	"errors"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/organization/organization/mock"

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

	for _, tt := range []struct {
		name            string
		organizationErr error
		memberErr       error
		transactionErr  error
		want            domain.Organization
		wantErr         error
	}{
		{name: "creates organization and creator membership", want: created},
		{name: "organization creation fails", organizationErr: repositoryErr, wantErr: repositoryErr},
		{name: "creator membership creation fails", memberErr: memberErr, wantErr: memberErr},
		{name: "transaction fails", transactionErr: transactionErr, wantErr: transactionErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			controller := gomock.NewController(t)
			repository := mock.NewMockOrganizationRepository(controller)
			members := mock.NewMockMemberService(controller)
			transactions := mock.NewMockTransactionManager(controller)

			transactionCall := transactions.EXPECT().InTransaction(ctx, gomock.Any())
			if tt.transactionErr != nil {
				transactionCall.Return(tt.transactionErr)
			} else {
				transactionCall.DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				})
				repository.EXPECT().Create(ctx, organization).Return(created, tt.organizationErr)
				if tt.organizationErr == nil {
					if tt.memberErr == nil {
						members.EXPECT().Create(ctx, member).Return(member, nil)
					} else {
						members.EXPECT().Create(ctx, member).Return(domain.OrganizationMember{}, tt.memberErr)
					}
				}
			}

			got, err := NewService(repository, transactions, members).Create(ctx, organization, member.UserID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.Organization{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestService_ListByUser(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("organization storage failed")
	organizations := []domain.Organization{{ID: "org-1", Name: "Acme", Slug: "acme"}}

	for _, tt := range []struct {
		name          string
		organizations []domain.Organization
		repositoryErr error
		want          []domain.Organization
		wantErr       error
	}{
		{name: "returns organizations", organizations: organizations, want: organizations},
		{name: "returns empty list", organizations: []domain.Organization{}, want: []domain.Organization{}},
		{name: "storage failure", repositoryErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := mock.NewMockOrganizationRepository(gomock.NewController(t))
			repository.EXPECT().ListByUser(ctx, "user-1").Return(tt.organizations, tt.repositoryErr)

			got, err := NewService(repository, nil, nil).ListByUser(ctx, "user-1")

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

func TestService_FindByUser(t *testing.T) {
	ctx := context.Background()
	organization := domain.Organization{ID: "org-1", Name: "Acme", Slug: "acme"}
	storageErr := errors.New("organization storage failed")

	for _, tt := range []struct {
		name          string
		result        domain.Organization
		repositoryErr error
		want          domain.Organization
		wantErr       error
	}{
		{name: "returns organization for member", result: organization, want: organization},
		{name: "organization or membership not found", repositoryErr: domain.ErrOrganizationNotFound, wantErr: domain.ErrOrganizationNotFound},
		{name: "storage failure", repositoryErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := mock.NewMockOrganizationRepository(gomock.NewController(t))
			repository.EXPECT().FindByUser(ctx, "org-1", "user-1").Return(tt.result, tt.repositoryErr)

			got, err := NewService(repository, nil, nil).FindByUser(ctx, "org-1", "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.Organization{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestService_UpdateByUser(t *testing.T) {
	ctx := context.Background()
	organization := domain.Organization{ID: "org-1", Name: "Acme Updated", Slug: "acme"}
	storageErr := errors.New("organization storage failed")

	for _, tt := range []struct {
		name          string
		result        domain.Organization
		repositoryErr error
		want          domain.Organization
		wantErr       error
	}{
		{name: "updates organization for member", result: organization, want: organization},
		{name: "organization or membership not found", repositoryErr: domain.ErrOrganizationNotFound, wantErr: domain.ErrOrganizationNotFound},
		{name: "storage failure", repositoryErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := mock.NewMockOrganizationRepository(gomock.NewController(t))
			repository.EXPECT().UpdateByUser(ctx, organization, "user-1").Return(tt.result, tt.repositoryErr)

			got, err := NewService(repository, nil, nil).UpdateByUser(ctx, organization, "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, domain.Organization{}, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestService_DeleteByUser(t *testing.T) {
	ctx := context.Background()
	storageErr := errors.New("organization storage failed")

	for _, tt := range []struct {
		name          string
		repositoryErr error
		wantErr       error
	}{
		{name: "deletes organization for member"},
		{name: "organization or membership not found", repositoryErr: domain.ErrOrganizationNotFound, wantErr: domain.ErrOrganizationNotFound},
		{name: "storage failure", repositoryErr: storageErr, wantErr: storageErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := mock.NewMockOrganizationRepository(gomock.NewController(t))
			repository.EXPECT().DeleteByUser(ctx, "org-1", "user-1").Return(tt.repositoryErr)

			err := NewService(repository, nil, nil).DeleteByUser(ctx, "org-1", "user-1")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
