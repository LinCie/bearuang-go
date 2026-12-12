//go:build integration

package integration

import (
	"net/http"
	"testing"

	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestProductLifecycle(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	require.Equal(t, catalogue.User.ID, product.CreatedBy)
	require.Len(t, product.Variants, 1)
	url := "/v1/products/" + product.ID + "/"

	response := catalogue.Request(t, http.MethodPatch, url, `{"name":"Coffee updated","status":"inactive"}`)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var updated fixture.Product
	testutil.DecodeData(t, response, &updated)
	require.Equal(t, product.ID, updated.ID)
	require.Equal(t, "Coffee updated", updated.Name)

	response = catalogue.Request(t, http.MethodGet, url, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var fetched fixture.Product
	testutil.DecodeData(t, response, &fetched)
	require.Equal(t, updated.Name, fetched.Name)
	require.Equal(t, "inactive", fetched.Status)
	require.Len(t, fetched.Variants, 1)
	require.Equal(t, product.Variants[0].ID, fetched.Variants[0].ID)

	response = catalogue.Request(t, http.MethodDelete, url, "")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)
	variantURL := url + "variants/" + product.Variants[0].ID + "/"
	testutil.RequireErrorResponse(t, catalogue.Request(t, http.MethodGet, variantURL, ""), http.StatusNotFound, "NOT_FOUND")

	response = catalogue.Request(t, http.MethodDelete, url+"permanent", "")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)
}

func TestProductOrganizationIsolation(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	other := fixture.NewOrganization(t, catalogue, "Other", "other")
	foreign := fixture.NewProduct(t, catalogue, other.ID, "Other product")
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")

	response := catalogue.Request(t, http.MethodGet, "/v1/products/", "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var products []fixture.Product
	testutil.DecodeData(t, response, &products)
	require.Len(t, products, 1)
	require.Equal(t, product.ID, products[0].ID)

	response = catalogue.Request(t, http.MethodGet, "/v1/products/"+foreign.ID+"/", "")
	testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
}

func TestProductCreateWithVariants(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	body := `{"name":"Tea","variants":[
		{"name":"Hot","price":12000,"stock":2,"sku":"tea-hot"},
		{"name":"Iced","price":13000,"stock":3,"sku":"tea-iced"}
	]}`
	response := catalogue.Request(t, http.MethodPost, "/v1/products/", body)
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var product fixture.Product
	testutil.DecodeData(t, response, &product)
	require.Len(t, product.Variants, 2)

	response = catalogue.Request(t, http.MethodGet, "/v1/products/"+product.ID+"/variants/", "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var variants []fixture.ProductVariant
	testutil.DecodeData(t, response, &variants)
	require.ElementsMatch(t, product.Variants, variants)
}
