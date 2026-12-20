//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/catalogue/category"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/httpx"
	"bearuang/tests/testutil"

	"github.com/stretchr/testify/require"
)

func TestCategory_OrganizationHierarchyIsIsolated(t *testing.T) {
	// Given
	server, user, organization, _ := setupCatalogue(t)
	otherOrganization := testutil.CreateOrganization(
		t,
		server.Client(),
		server.URL,
		user.SessionCookie,
		`{"name":"Other Catalogue","slug":"other-catalogue"}`,
	)

	root := createCategory(t, server, user, organization, `{"name":"Beverages"}`)
	child := createCategory(t, server, user, organization, `{"name":"Coffee","parent_id":"`+root.ID+`"}`)
	otherRoot := createCategory(t, server, user, otherOrganization, `{"name":"Beverages"}`)

	require.NotEqual(t, root.ID, otherRoot.ID)

	// When
	response := testutil.DoJSON(
		t,
		server.Client(),
		http.MethodGet,
		server.URL+"/v1/categories/?limit=1&offset=0",
		nil,
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusOK, response.StatusCode)

	var envelope httpx.DataWithPaginationResponse[category.CategoryResponse]
	require.NoError(t, json.NewDecoder(response.Body).Decode(&envelope))
	require.NoError(t, response.Body.Close())
	require.Equal(t, []category.CategoryResponse{root}, envelope.Data)
	require.Equal(t, pagination.Metadata{Limit: 1, Offset: 0, Total: 2}, envelope.Pagination)
	require.NotEmpty(t, child.ID)

	// When
	response = testutil.DoJSON(
		t,
		server.Client(),
		http.MethodGet,
		server.URL+"/v1/categories/"+otherRoot.ID+"/",
		nil,
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusNotFound, response.StatusCode)
}

func TestCategory_RejectsBlankName(t *testing.T) {
	// Given
	server, user, organization, _ := setupCatalogue(t)

	// When
	response := testutil.DoJSON(
		t,
		server.Client(),
		http.MethodPost,
		server.URL+"/v1/categories/",
		[]byte(`{"name":"  "}`),
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusBadRequest, response.StatusCode)
}

func TestCategory_RejectsCycleAndDeletionOfNonEmptyCategory(t *testing.T) {
	// Given
	server, user, organization, _ := setupCatalogue(t)
	root := createCategory(t, server, user, organization, `{"name":"Beverages"}`)
	child := createCategory(t, server, user, organization, `{"name":"Coffee","parent_id":"`+root.ID+`"}`)

	// When
	response := testutil.DoJSON(
		t,
		server.Client(),
		http.MethodPatch,
		server.URL+"/v1/categories/"+root.ID+"/",
		[]byte(`{"name":"Beverages","parent_id":"`+child.ID+`"}`),
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusConflict, response.StatusCode)

	// When
	response = testutil.DoJSON(
		t,
		server.Client(),
		http.MethodDelete,
		server.URL+"/v1/categories/"+root.ID+"/",
		nil,
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusConflict, response.StatusCode)
}

func createCategory(
	t *testing.T,
	server *httptest.Server,
	user testutil.RegisteredUser,
	organization domain.Organization,
	body string,
) category.CategoryResponse {
	t.Helper()

	response := testutil.DoJSON(
		t,
		server.Client(),
		http.MethodPost,
		server.URL+"/v1/categories/",
		[]byte(body),
		user.SessionCookie,
		organization.ID,
	)
	require.Equal(t, http.StatusCreated, response.StatusCode)

	var created category.CategoryResponse
	testutil.DecodeData(t, response, &created)
	return created
}
