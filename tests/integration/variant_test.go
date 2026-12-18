//go:build integration

package integration

import (
	"net/http"
	"testing"

	"bearuang/internal/domain"
	variantapi "bearuang/internal/module/catalogue/variant"
	"bearuang/tests/testutil"

	"github.com/stretchr/testify/require"
)

func TestVariant_Create(t *testing.T) {
	t.Run("creates variant for product", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/"
		body := `{"name":"Large","description":"A large smooth roast","price":1000,"currency":"IDR","stock":5,"sku":"coffee-large","status":"active"}`

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodPost, url, []byte(body), user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusCreated, response.StatusCode)
		var variant variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &variant)
		require.NotEmpty(t, variant.ID)
		require.Equal(t, user.ID, variant.CreatedBy)
		require.Equal(t, product.ID, variant.ProductID)
		require.NotNil(t, variant.Description)
		require.Equal(t, "A large smooth roast", *variant.Description)
	})
	t.Run("creates variant without optional description", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		url := server.URL + "/v1/products/" + product.ID + "/variants/"
		body := `{"name":"Regular","price":1000,"stock":2,"sku":"coffee-regular"}`

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodPost, url, []byte(body), user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusCreated, response.StatusCode)
		var variant variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &variant)
		require.Nil(t, variant.Description)
	})
}

func TestVariant_List(t *testing.T) {
	t.Run("returns variants belonging to product", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/"
		body := `{"name":"Large","description":"A large smooth roast","price":1000,"currency":"IDR","stock":5,"sku":"coffee-large","status":"active"}`
		response := testutil.DoJSON(t, server.Client(), http.MethodPost, url, []byte(body), user.SessionCookie, org.ID)
		require.Equal(t, http.StatusCreated, response.StatusCode)
		var variant variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &variant)

		// When
		response = testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var variants []variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &variants)
		require.Contains(t, variants, variant)
	})
	t.Run("returns variants supplied during product creation", func(t *testing.T) {
		// Given
		server, user, org, _ := setupCatalogue(t)
		product := createProductWithVariants(t, server, user, org)
		url := server.URL + "/v1/products/" + product.ID + "/variants/"

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var variants []variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &variants)
		expected := make([]variantapi.ProductVariantResponse, 0, len(product.Variants))
		for _, nested := range product.Variants {
			expected = append(expected, variantapi.ProductVariantResponse(nested))
		}
		require.ElementsMatch(t, expected, variants)
	})
	t.Run("returns empty list for product in another organization", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		other := testutil.CreateOrganization(t, server.Client(), server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
		foreign := f.NewProduct(t, other, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, foreign)
		url := server.URL + "/v1/products/" + foreign.ID + "/variants/"

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var variants []variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &variants)
		require.Empty(t, variants)
	})
}

func TestVariant_ListSearch(t *testing.T) {
	// Given
	server, user, org, f := setupCatalogue(t)
	product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
	url := server.URL + "/v1/products/" + product.ID + "/variants/"
	for _, body := range []string{
		`{"name":"Vanilla Latte","description":"Sweet roast","price":1000,"stock":2,"sku":"variant-name"}`,
		`{"name":"Special Roast","description":"Dark roast","price":1000,"stock":2,"sku":"LATTE-200"}`,
		`{"name":"Seasonal Drink","description":"Cacao nibs","price":1000,"stock":2,"sku":"variant-description"}`,
	} {
		response := testutil.DoJSON(t, server.Client(), http.MethodPost, url, []byte(body), user.SessionCookie, org.ID)
		require.Equal(t, http.StatusCreated, response.StatusCode)
		testutil.CloseResponse(t, response)
	}

	tests := []struct {
		search   string
		wantName string
	}{
		{"vanilla", "Vanilla Latte"},
		{"latte-2", "Special Roast"},
		{"cacao", "Seasonal Drink"},
	}

	for _, tc := range tests {
		t.Run(tc.search, func(t *testing.T) {
			// When
			response := testutil.DoJSON(t, server.Client(), http.MethodGet, url+"?search="+tc.search, nil, user.SessionCookie, org.ID)

			// Then
			require.Equal(t, http.StatusOK, response.StatusCode)
			var variants []variantapi.ProductVariantResponse
			testutil.DecodeData(t, response, &variants)
			require.Len(t, variants, 1)
			require.Equal(t, tc.wantName, variants[0].Name)
		})
	}
}

func TestVariant_Find(t *testing.T) {
	t.Run("returns product variant", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var fetched variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &fetched)
		require.Equal(t, variant.ID, fetched.ID)
		require.Equal(t, product.ID, fetched.ProductID)
	})
	t.Run("returns not found for soft deleted variant", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"
		response := testutil.DoJSON(t, server.Client(), http.MethodDelete, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		// When
		response = testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)

		// Then
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
	})
	t.Run("returns not found for variant in another organization", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		other := testutil.CreateOrganization(t, server.Client(), server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
		foreign := f.NewProduct(t, other, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		variant := f.NewProductVariant(t, foreign)
		url := server.URL + "/v1/products/" + foreign.ID + "/variants/" + variant.ID + "/"

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)

		// Then
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
	})
}

func TestVariant_Update(t *testing.T) {
	t.Run("updates product variant", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"
		body := `{"name":"Large updated","description":"Updated roast notes","price":17500,"currency":"USD","stock":4,"sku":"coffee-large-v2","status":"inactive"}`

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodPatch, url, []byte(body), user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var updated variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &updated)
		require.Equal(t, variant.ID, updated.ID)
		require.Equal(t, "Large updated", updated.Name)
		require.NotNil(t, updated.Description)
		require.Equal(t, "Updated roast notes", *updated.Description)

		response = testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		var fetched variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &fetched)
		require.Equal(t, updated, fetched)

		body = `{"name":"Large updated","description":null,"price":17500,"currency":"USD","stock":4,"sku":"coffee-large-v2","status":"inactive"}`

		// When
		response = testutil.DoJSON(t, server.Client(), http.MethodPatch, url, []byte(body), user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var cleared variantapi.ProductVariantResponse
		testutil.DecodeData(t, response, &cleared)
		require.Nil(t, cleared.Description)

		response = testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		testutil.DecodeData(t, response, &fetched)
		require.Nil(t, fetched.Description)
	})
}

func TestVariant_SoftDelete(t *testing.T) {
	t.Run("soft deletes product variant", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodDelete, url, nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)
	})
}

func TestVariant_PermanentDelete(t *testing.T) {
	t.Run("permanently deletes soft deleted variant", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"
		response := testutil.DoJSON(t, server.Client(), http.MethodDelete, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		// When
		response = testutil.DoJSON(t, server.Client(), http.MethodDelete, url+"permanent", nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)
	})
}
