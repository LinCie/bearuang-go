package testutil

import (
	"net/http"
	"testing"

	"bearuang/internal/domain"

	"github.com/stretchr/testify/require"
)

// CreateOrganization uses the API so the authenticated user also gains membership.
func CreateOrganization(t *testing.T, client *http.Client, serverURL string, cookie *http.Cookie, body string) domain.Organization {
	t.Helper()
	response := DoJSON(t, client, http.MethodPost, serverURL+"/v1/organizations/", []byte(body), cookie, "")
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var org domain.Organization
	DecodeData(t, response, &org)
	require.NotEmpty(t, org.ID)
	return org
}
