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

func TestProductLifecycle(t *testing.T) {
	server, _ := testutil.NewTestServer(t)
	client := server.Client()
	user := testutil.NewRegisteredUser(t, client, server.URL)
	org := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Catalogue Integration","slug":"catalogue-integration"}`)

	response := testutil.DoJSON(t, client, http.MethodPost, server.URL+"/v1/products/", []byte(`{"name":"Coffee"}`), user.SessionCookie, org.ID)
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var product domain.Product
	testutil.DecodeData(t, response, &product)
	require.NotEmpty(t, product.ID)
	require.Equal(t, user.ID, product.CreatedBy)
	require.Len(t, product.Variants, 1)
	url := server.URL + "/v1/products/" + product.ID + "/"

	response = testutil.DoJSON(t, client, http.MethodPatch, url, []byte(`{"name":"Coffee updated","status":"inactive"}`), user.SessionCookie, org.ID)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var updated domain.Product
	testutil.DecodeData(t, response, &updated)
	require.Equal(t, product.ID, updated.ID)
	require.Equal(t, "Coffee updated", updated.Name)

	response = testutil.DoJSON(t, client, http.MethodGet, url, nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var fetched domain.Product
	testutil.DecodeData(t, response, &fetched)
	require.Equal(t, updated.Name, fetched.Name)
	require.Equal(t, domain.CatalogueStatusInactive, fetched.Status)
	require.Len(t, fetched.Variants, 1)
	require.Equal(t, product.Variants[0].ID, fetched.Variants[0].ID)

	response = testutil.DoJSON(t, client, http.MethodDelete, url, nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)
	variantURL := url + "variants/" + product.Variants[0].ID + "/"
	response = testutil.DoJSON(t, client, http.MethodGet, variantURL, nil, user.SessionCookie, org.ID)
	testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")

	response = testutil.DoJSON(t, client, http.MethodDelete, url+"permanent", nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)
}

func TestProductOrganizationIsolation(t *testing.T) {
	server, db := testutil.NewTestServer(t)
	client := server.Client()
	user := testutil.NewRegisteredUser(t, client, server.URL)
	org := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Catalogue Integration","slug":"catalogue-integration"}`)
	other := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
	f := fixture.NewDatabase(db)
	principal := domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser}
	foreign := f.NewProduct(t, other, principal)
	product := f.NewProduct(t, org, principal)

	response := testutil.DoJSON(t, client, http.MethodGet, server.URL+"/v1/products/", nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var products []domain.Product
	testutil.DecodeData(t, response, &products)
	require.Len(t, products, 1)
	require.Equal(t, product.ID, products[0].ID)

	response = testutil.DoJSON(t, client, http.MethodGet, server.URL+"/v1/products/"+foreign.ID+"/", nil, user.SessionCookie, org.ID)
	testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
}

func TestProductCreateWithVariants(t *testing.T) {
	server, _ := testutil.NewTestServer(t)
	client := server.Client()
	user := testutil.NewRegisteredUser(t, client, server.URL)
	org := testutil.CreateOrganization(t, client, server.URL, user.SessionCookie, `{"name":"Catalogue Integration","slug":"catalogue-integration"}`)

	body := `{"name":"Tea","variants":[
		{"name":"Hot","price":12000,"stock":2,"sku":"tea-hot"},
		{"name":"Iced","price":13000,"stock":3,"sku":"tea-iced"}
	]}`
	response := testutil.DoJSON(t, client, http.MethodPost, server.URL+"/v1/products/", []byte(body), user.SessionCookie, org.ID)
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var product domain.Product
	testutil.DecodeData(t, response, &product)
	require.Len(t, product.Variants, 2)

	response = testutil.DoJSON(t, client, http.MethodGet, server.URL+"/v1/products/"+product.ID+"/variants/", nil, user.SessionCookie, org.ID)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var variants []domain.ProductVariant
	testutil.DecodeData(t, response, &variants)
	require.ElementsMatch(t, product.Variants, variants)
}
