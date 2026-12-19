//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bearuang/internal/domain"
	"bearuang/internal/module/inventory/warehouse"
	"bearuang/internal/pagination"
	"bearuang/internal/platform/httpx"
	"bearuang/tests/testutil"

	"github.com/stretchr/testify/require"
)

func TestWarehouse_OrganizationIsIsolatedAndPaginated(t *testing.T) {
	// Given
	server, user, organization, _ := setupCatalogue(t)
	otherOrganization := testutil.CreateOrganization(
		t,
		server.Client(),
		server.URL,
		user.SessionCookie,
		`{"name":"Other Inventory","slug":"other-inventory"}`,
	)

	first := createWarehouse(t, server, user, organization, `{"name":"Alpha Hub"}`)
	second := createWarehouse(t, server, user, organization, `{"name":"Beta Depot"}`)
	other := createWarehouse(t, server, user, otherOrganization, `{"name":"Alpha Hub"}`)

	require.NotEqual(t, first.ID, other.ID)

	// When
	response := testutil.DoJSON(
		t,
		server.Client(),
		http.MethodGet,
		server.URL+"/v1/warehouses?limit=1&offset=0",
		nil,
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusOK, response.StatusCode)

	var envelope httpx.DataWithPaginationResponse[warehouse.WarehouseResponse]
	require.NoError(t, json.NewDecoder(response.Body).Decode(&envelope))
	require.NoError(t, response.Body.Close())
	require.Equal(t, []warehouse.WarehouseResponse{first}, envelope.Data)
	require.Equal(t, pagination.Metadata{Limit: 1, Offset: 0, Total: 2}, envelope.Pagination)

	// When
	response = testutil.DoJSON(
		t,
		server.Client(),
		http.MethodGet,
		server.URL+"/v1/warehouses/"+other.ID,
		nil,
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusNotFound, response.StatusCode)

	// Keep second used so intent is explicit.
	require.NotEmpty(t, second.ID)
}

func TestWarehouse_SoftDeleteAndPermanentDeleteLifecycle(t *testing.T) {
	// Given
	server, user, organization, _ := setupCatalogue(t)
	created := createWarehouse(t, server, user, organization, `{"name":"Main Warehouse"}`)

	// When: permanent delete before soft delete is rejected
	response := testutil.DoJSON(
		t,
		server.Client(),
		http.MethodDelete,
		server.URL+"/v1/warehouses/"+created.ID+"/permanent",
		nil,
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusConflict, response.StatusCode)

	// When: soft delete succeeds
	response = testutil.DoJSON(
		t,
		server.Client(),
		http.MethodDelete,
		server.URL+"/v1/warehouses/"+created.ID,
		nil,
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusNoContent, response.StatusCode)

	// When: permanent delete succeeds after soft delete
	response = testutil.DoJSON(
		t,
		server.Client(),
		http.MethodDelete,
		server.URL+"/v1/warehouses/"+created.ID+"/permanent",
		nil,
		user.SessionCookie,
		organization.ID,
	)

	// Then
	require.Equal(t, http.StatusNoContent, response.StatusCode)
}

func createWarehouse(
	t *testing.T,
	server *httptest.Server,
	user testutil.RegisteredUser,
	organization domain.Organization,
	body string,
) warehouse.WarehouseResponse {
	t.Helper()

	response := testutil.DoJSON(
		t,
		server.Client(),
		http.MethodPost,
		server.URL+"/v1/warehouses",
		[]byte(body),
		user.SessionCookie,
		organization.ID,
	)
	require.Equal(t, http.StatusCreated, response.StatusCode)

	var created warehouse.WarehouseResponse
	testutil.DecodeData(t, response, &created)
	return created
}
