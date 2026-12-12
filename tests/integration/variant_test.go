//go:build integration

package integration

import (
	"net/http"
	"testing"

	"bearuang/internal/domain"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestVariantLifecycle(t *testing.T) {
	server, db := testutil.NewTestServer(t)
	client := server.Client()
	user := testutil.NewRegisteredUser(t, client, server.URL)
	org := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Catalogue Integration","slug":"catalogue-integration"}`)
	f := fixture.NewDatabase(db)
	principal := domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser}
	product := f.NewProduct(t, org, principal)
	f.NewProductVariant(t, product)

	variantsURL := server.URL + "/v1/products/" + product.ID + "/variants/"
	body := `{"name":"Large","price":1000,"currency":"IDR","stock":5,"sku":"coffee-large","status":"active"}`
	response := testutil.DoJSON(t, client, http.MethodPost, variantsURL, []byte(body), user.SessionCookie, org.ID)
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var variant domain.ProductVariant
	testutil.DecodeData(t, response, &variant)
	require.NotEmpty(t, variant.ID)
	require.Equal(t, user.ID, variant.CreatedBy)
	require.Equal(t, product.ID, variant.ProductID)
	url := variantsURL + variant.ID + "/"

	response = testutil.DoJSON(t, client, http.MethodGet, variantsURL, nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var variants []domain.ProductVariant
	testutil.DecodeData(t, response, &variants)
	require.Contains(t, variants, variant)

	body = `{"name":"Large updated","price":17500,"currency":"USD","stock":4,"sku":"coffee-large-v2","status":"inactive"}`
	response = testutil.DoJSON(t, client, http.MethodPatch, url, []byte(body), user.SessionCookie, org.ID)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var updated domain.ProductVariant
	testutil.DecodeData(t, response, &updated)
	require.Equal(t, variant.ID, updated.ID)
	require.Equal(t, "Large updated", updated.Name)

	response = testutil.DoJSON(t, client, http.MethodGet, url, nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var fetched domain.ProductVariant
	testutil.DecodeData(t, response, &fetched)
	require.Equal(t, updated, fetched)

	response = testutil.DoJSON(t, client, http.MethodDelete, url, nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)
	response = testutil.DoJSON(t, client, http.MethodGet, url, nil, user.SessionCookie, org.ID)
	testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")

	response = testutil.DoJSON(t, client, http.MethodDelete, url+"permanent", nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)
}

func TestVariantOrganizationIsolation(t *testing.T) {
	server, db := testutil.NewTestServer(t)
	client := server.Client()
	user := testutil.NewRegisteredUser(t, client, server.URL)
	org := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Catalogue Integration","slug":"catalogue-integration"}`)
	other := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
	f := fixture.NewDatabase(db)
	principal := domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser}
	foreign := f.NewProduct(t, other, principal)
	variant := f.NewProductVariant(t, foreign)
	url := server.URL + "/v1/products/" + foreign.ID + "/variants/"

	response := testutil.DoJSON(t, client, http.MethodGet, url, nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var variants []domain.ProductVariant
	testutil.DecodeData(t, response, &variants)
	require.Empty(t, variants)

	response = testutil.DoJSON(t, client, http.MethodGet, url+variant.ID+"/", nil, user.SessionCookie, org.ID)
	testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
}
