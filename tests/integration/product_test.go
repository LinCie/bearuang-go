//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bearuang/internal/domain"
	productapi "bearuang/internal/module/catalogue/product"
	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func setupCatalogue(t *testing.T) (*httptest.Server, testutil.RegisteredUser, domain.Organization, fixture.Database) {
	t.Helper()
	server, db := testutil.NewTestServer(t)
	user := testutil.NewRegisteredUser(t, server.Client(), server.URL)
	org := testutil.CreateOrganization(t, server.Client(), server.URL, user.SessionCookie, `{"name":"Catalogue Integration","slug":"catalogue-integration"}`)
	return server, user, org, fixture.NewDatabase(db)
}

func createProductWithVariants(t *testing.T, server *httptest.Server, user testutil.RegisteredUser, org domain.Organization) productapi.ProductResponse {
	t.Helper()
	body := `{"name":"Tea","description":"A fragrant tea","variants":[
  {"name":"Hot","description":"Served hot","price":12000,"stock":2,"sku":"tea-hot"},
  {"name":"Iced","description":"Served cold","price":13000,"stock":3,"sku":"tea-iced"}
 ]}`
	response := testutil.DoJSON(t, server.Client(), http.MethodPost, server.URL+"/v1/products/", []byte(body), user.SessionCookie, org.ID)
	require.Equal(t, http.StatusCreated, response.StatusCode)
	var product productapi.ProductResponse
	testutil.DecodeData(t, response, &product)
	return product
}

func TestProduct_Create(t *testing.T) {
	t.Run("creates product with default variant", func(t *testing.T) {
		// Given
		server, user, org, _ := setupCatalogue(t)
		body := `{"name":"Coffee","description":"A freshly brewed coffee"}`

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodPost, server.URL+"/v1/products/", []byte(body), user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusCreated, response.StatusCode)
		var product productapi.ProductResponse
		testutil.DecodeData(t, response, &product)
		require.NotEmpty(t, product.ID)
		require.Equal(t, user.ID, product.CreatedBy)
		require.Equal(t, "A freshly brewed coffee", product.Description)
		require.Len(t, product.Variants, 1)
	})
	t.Run("creates product with supplied variants", func(t *testing.T) {
		// Given
		server, user, org, _ := setupCatalogue(t)

		// When
		product := createProductWithVariants(t, server, user, org)

		// Then
		require.Len(t, product.Variants, 2)
	})
}

func TestProduct_List(t *testing.T) {
	t.Run("returns only products belonging to current organization", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		other := testutil.CreateOrganization(t, server.Client(), server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
		principal := domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser}
		f.NewProduct(t, other, principal)
		product := f.NewProduct(t, org, principal)

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodGet, server.URL+"/v1/products/", nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var products []productapi.ProductResponse
		testutil.DecodeData(t, response, &products)
		require.Len(t, products, 1)
		require.Equal(t, product.ID, products[0].ID)
	})
}

func TestProduct_ListCategory(t *testing.T) {
	// Given
	server, user, org, f := setupCatalogue(t)
	principal := domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser}
	root := f.NewCategory(t, org, "Electronics", nil)
	child := f.NewCategory(t, org, "Computers", &root.ID)
	leaf := f.NewCategory(t, org, "Laptops", &child.ID)
	item := f.NewProduct(t, org, principal)
	f.AssignProductCategory(t, item, leaf)
	f.NewProduct(t, org, principal)

	tests := []struct {
		query string
		want  int
	}{
		{"category_id=" + root.ID, 1},
		{"category_id=" + root.ID + "&search=coffee", 1},
		{"category_id=" + root.ID + "&search=tea", 0},
	}

	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			// When
			response := testutil.DoJSON(t, server.Client(), http.MethodGet, server.URL+"/v1/products/?"+tc.query, nil, user.SessionCookie, org.ID)

			// Then
			require.Equal(t, http.StatusOK, response.StatusCode)
			var products []productapi.ProductResponse
			testutil.DecodeData(t, response, &products)
			require.Len(t, products, tc.want)
			if tc.want > 0 {
				require.Equal(t, item.ID, products[0].ID)
			}
		})
	}
}

func TestProduct_ListSearch(t *testing.T) {
	// Given
	server, user, org, _ := setupCatalogue(t)
	for _, body := range []string{
		`{"name":"Vanilla Latte","description":"Sweet and creamy"}`,
		`{"name":"Cold Brew","description":"Cacao with oat milk"}`,
	} {
		response := testutil.DoJSON(t, server.Client(), http.MethodPost, server.URL+"/v1/products/", []byte(body), user.SessionCookie, org.ID)
		require.Equal(t, http.StatusCreated, response.StatusCode)
		testutil.CloseResponse(t, response)
	}

	tests := []struct {
		search   string
		wantName string
	}{
		{"LATTE", "Vanilla Latte"},
		{"cacao", "Cold Brew"},
	}

	for _, tc := range tests {
		t.Run(tc.search, func(t *testing.T) {
			// When
			response := testutil.DoJSON(t, server.Client(), http.MethodGet, server.URL+"/v1/products/?search="+tc.search, nil, user.SessionCookie, org.ID)

			// Then
			require.Equal(t, http.StatusOK, response.StatusCode)
			var products []productapi.ProductResponse
			testutil.DecodeData(t, response, &products)
			require.Len(t, products, 1)
			require.Equal(t, tc.wantName, products[0].Name)
			require.NotEmpty(t, products[0].Description)
		})
	}
}

func TestProduct_Find(t *testing.T) {
	t.Run("returns product with its variants", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/"

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var fetched productapi.ProductResponse
		testutil.DecodeData(t, response, &fetched)
		require.Equal(t, product.ID, fetched.ID)
		require.Len(t, fetched.Variants, 1)
		require.Equal(t, variant.ID, fetched.Variants[0].ID)
	})
	t.Run("returns not found for product in another organization", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		other := testutil.CreateOrganization(t, server.Client(), server.URL, user.SessionCookie, `{"name":"Other","slug":"other"}`)
		foreign := f.NewProduct(t, other, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		url := server.URL + "/v1/products/" + foreign.ID + "/"

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)

		// Then
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
	})
}

func TestProduct_Update(t *testing.T) {
	t.Run("updates product name and status", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/"
		body := `{"name":"Coffee updated","description":"An updated coffee description","status":"inactive"}`

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodPatch, url, []byte(body), user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusOK, response.StatusCode)
		var updated productapi.ProductResponse
		testutil.DecodeData(t, response, &updated)
		require.Equal(t, product.ID, updated.ID)
		require.Equal(t, "Coffee updated", updated.Name)
		require.Equal(t, "An updated coffee description", updated.Description)

		response = testutil.DoJSON(t, server.Client(), http.MethodGet, url, nil, user.SessionCookie, org.ID)
		require.Equal(t, http.StatusOK, response.StatusCode)
		var fetched productapi.ProductResponse
		testutil.DecodeData(t, response, &fetched)
		require.Equal(t, updated.Name, fetched.Name)
		require.Equal(t, domain.CatalogueStatusInactive, fetched.Status)
		require.Len(t, fetched.Variants, 1)
		require.Equal(t, variant.ID, fetched.Variants[0].ID)
	})
}

func TestProduct_SoftDelete(t *testing.T) {
	t.Run("soft deletes product and its variants", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		variant := f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/"

		// When
		response := testutil.DoJSON(t, server.Client(), http.MethodDelete, url, nil, user.SessionCookie, org.ID)

		// Then
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		variantURL := url + "variants/" + variant.ID + "/"
		response = testutil.DoJSON(t, server.Client(), http.MethodGet, variantURL, nil, user.SessionCookie, org.ID)
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
	})
}

func TestProduct_PermanentDelete(t *testing.T) {
	t.Run("permanently deletes soft deleted product", func(t *testing.T) {
		// Given
		server, user, org, f := setupCatalogue(t)
		product := f.NewProduct(t, org, domain.Principal{ID: user.ID, Kind: domain.PrincipalKindUser})
		f.NewProductVariant(t, product)
		url := server.URL + "/v1/products/" + product.ID + "/"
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
