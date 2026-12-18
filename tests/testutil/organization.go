package testutil

import (
	"net/http"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/organization/organization"

	"github.com/stretchr/testify/require"
)

// CreateOrganization uses the API so the authenticated user also gains membership.
func CreateOrganization(t *testing.T, client *http.Client, serverURL string, cookie *http.Cookie, body string) domain.Organization {
	t.Helper()
	response := DoJSON(t, client, http.MethodPost, serverURL+"/v1/organizations/", []byte(body), cookie, "")
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var org organization.OrganizationResponse
	DecodeData(t, response, &org)
	require.NotEmpty(t, org.ID)
	return domain.Organization{ID: org.ID, Name: org.Name, Slug: org.Slug}
}
