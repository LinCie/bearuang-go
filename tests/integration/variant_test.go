//go:build integration

package integration

import (
	"net/http"
	"testing"

	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestVariantLifecycle(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	variant := fixture.NewProductVariant(t, catalogue, catalogue.Organization.ID, product.ID, "Large", "coffee-large")
	require.Equal(t, catalogue.User.ID, variant.CreatedBy)
	require.Equal(t, product.ID, variant.ProductID)
	variantsURL := "/v1/products/" + product.ID + "/variants/"
	url := variantsURL + variant.ID + "/"

	response := catalogue.Request(t, http.MethodGet, variantsURL, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var variants []fixture.ProductVariant
	testutil.DecodeData(t, response, &variants)
	require.Contains(t, variants, variant)

	body := `{"name":"Large updated","price":17500,"currency":"USD","stock":4,"sku":"coffee-large-v2","status":"inactive"}`
	response = catalogue.Request(t, http.MethodPatch, url, body)
	require.Equal(t, http.StatusOK, response.StatusCode)
	var updated fixture.ProductVariant
	testutil.DecodeData(t, response, &updated)
	require.Equal(t, variant.ID, updated.ID)
	require.Equal(t, "Large updated", updated.Name)

	response = catalogue.Request(t, http.MethodGet, url, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var fetched fixture.ProductVariant
	testutil.DecodeData(t, response, &fetched)
	require.Equal(t, updated, fetched)

	response = catalogue.Request(t, http.MethodDelete, url, "")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)
	testutil.RequireErrorResponse(t, catalogue.Request(t, http.MethodGet, url, ""), http.StatusNotFound, "NOT_FOUND")

	response = catalogue.Request(t, http.MethodDelete, url+"permanent", "")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)
}

func TestVariantOrganizationIsolation(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	other := fixture.NewOrganization(t, catalogue, "Other", "other")
	foreign := fixture.NewProduct(t, catalogue, other.ID, "Other product")
	require.Len(t, foreign.Variants, 1)
	url := "/v1/products/" + foreign.ID + "/variants/"

	response := catalogue.Request(t, http.MethodGet, url, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var variants []fixture.ProductVariant
	testutil.DecodeData(t, response, &variants)
	require.Empty(t, variants)

	response = catalogue.Request(t, http.MethodGet, url+foreign.Variants[0].ID+"/", "")
	testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
}
