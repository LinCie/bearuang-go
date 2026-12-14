//go:build integration

package integration

import (
	"net/http"
	"testing"

	"bearuang/internal/domain"
	"bearuang/tests/testutil"

	"github.com/stretchr/testify/require"
)

func TestVariant_Create(t *testing.T) {
	t.Run("creates variant for product", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/"
		body := `{"name":"Large","price":1000,"currency":"IDR","stock":5,"sku":"coffee-large","status":"active"}`

		response := testutil.DoJSON(t, server.Client(), http.MethodPost, url, []byte(body), user.SessionCookie, org.ID)
		require.Equal(t, http.StatusCreated, response.StatusCode)
		var variant domain.ProductVariant
		testutil.DecodeData(t, response, &variant)
		require.NotEmpty(t, variant.ID)
		require.Equal(t, user.ID, variant.CreatedBy)
		require.Equal(t, product.ID, variant.ProductID)
	})
}

func TestVariant_List(t *testing.T) {
	t.Run("returns variants belonging to product", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/"
		body := `{"name":"Large","price":1000,"currency":"IDR","stock":5,"sku":"coffee-large","status":"active"}`
		response := testutil.DoJSON(t, server.Client(), http.MethodPost, url, []byte(body), user.SessionCookie, org.ID)
		require.Equal(t, http.StatusCreated, response.StatusCode)
		var variant domain.ProductVariant
		testutil.DecodeData(t, response, &variant)

		response = testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		var variants []domain.ProductVariant
		testutil.DecodeData(t, response, &variants)
		require.Contains(t, variants, variant)
	})
	t.Run("returns variants supplied during product creation", func(t *testing.T) {
		server, user, org, _ := setupCatalogue(t)
		product := createProductWithVariants(t, server, user, org)
		url := server.URL + "/v1/products/" + product.ID + "/variants/"

		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		var variants []domain.ProductVariant
		testutil.DecodeData(t, response, &variants)
		require.ElementsMatch(t, product.Variants, variants)
	})
	t.Run("returns empty list for product in another organization", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		other := testutil.CreateOrganization(t, server.Client(), server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
		foreign := f.NewProduct(t, other, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, foreign)
		url := server.URL + "/v1/products/" + foreign.ID + "/variants/"

		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		var variants []domain.ProductVariant
		testutil.DecodeData(t, response, &variants)
		require.Empty(t, variants)
	})
}

func TestVariant_Find(t *testing.T) {
	t.Run("returns product variant", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"

		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		var fetched domain.ProductVariant
		testutil.DecodeData(t, response, &fetched)
		require.Equal(t, variant.ID, fetched.ID)
		require.Equal(t, product.ID, fetched.ProductID)
	})
	t.Run("returns not found for soft deleted variant", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"
		response := testutil.DoJSON(t, server.Client(), http.MethodDelete, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		response = testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
	})
	t.Run("returns not found for variant in another organization", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		other := testutil.CreateOrganization(t, server.Client(), server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
		foreign := f.NewProduct(t, other, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		variant := f.NewProductVariant(t, foreign)
		url := server.URL + "/v1/products/" + foreign.ID + "/variants/" + variant.ID + "/"

		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
	})
}

func TestVariant_Update(t *testing.T) {
	t.Run("updates product variant", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"
		body := `{"name":"Large updated","price":17500,"currency":"USD","stock":4,"sku":"coffee-large-v2","status":"inactive"}`

		response := testutil.DoJSON(t, server.Client(), http.MethodPatch, url, []byte(body), user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		var updated domain.ProductVariant
		testutil.DecodeData(t, response, &updated)
		require.Equal(t, variant.ID, updated.ID)
		require.Equal(t, "Large updated", updated.Name)

		response = testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		var fetched domain.ProductVariant
		testutil.DecodeData(t, response, &fetched)
		require.Equal(t, updated, fetched)
	})
}

func TestVariant_SoftDelete(t *testing.T) {
	t.Run("soft deletes product variant", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"

		response := testutil.DoJSON(t, server.Client(), http.MethodDelete, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)
	})
}

func TestVariant_PermanentDelete(t *testing.T) {
	t.Run("permanently deletes soft deleted variant", func(t *testing.T) {
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"
		response := testutil.DoJSON(t, server.Client(), http.MethodDelete, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		response = testutil.DoJSON(t, server.Client(), http.MethodDelete, url+"permanent", nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)
	})
}
