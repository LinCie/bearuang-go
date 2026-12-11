//go:build integration

package integration

import (
	"database/sql"
	"net/http"
	"testing"

	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestVariantCreate(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	variantsURL := "/v1/products/" + product.ID + "/variants/"
	initialVariantCount := testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE product_id = $1`, product.ID)

	t.Run("rejects invalid input without writing variants", func(t *testing.T) {
		for _, invalid := range []struct {
			name string
			body string
		}{
			{name: "missing required fields", body: `{}`},
			{name: "negative price", body: `{"name":"Invalid","price":-1,"stock":0,"sku":"invalid-price"}`},
			{name: "negative stock", body: `{"name":"Invalid","price":0,"stock":-1,"sku":"invalid-stock"}`},
			{name: "invalid status", body: `{"name":"Invalid","price":0,"stock":0,"sku":"invalid-status","status":"archived"}`},
		} {
			t.Run(invalid.name, func(t *testing.T) {
				response := catalogue.Request(t, http.MethodPost, variantsURL, invalid.body)
				testutil.RequireErrorResponse(t, response, http.StatusBadRequest, "BAD_REQUEST")
				require.Equal(t, initialVariantCount, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE product_id = $1`, product.ID))
			})
		}
	})

	t.Run("rejects a missing parent product", func(t *testing.T) {
		response := catalogue.Request(
			t,
			http.MethodPost,
			"/v1/products/00000000-0000-0000-0000-000000000001/variants/",
			`{"name":"Orphan","price":10,"stock":1,"sku":"orphan"}`,
		)
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		require.Equal(t, initialVariantCount, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE product_id = $1`, product.ID))
	})

	var large fixture.ProductVariant
	t.Run("creates a variant with default currency and status", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodPost, variantsURL, `{"name":"Large","price":15000,"stock":8,"sku":"coffee-large"}`)
		require.Equal(t, http.StatusCreated, response.StatusCode)
		testutil.DecodeData(t, response, &large)
		require.NotEmpty(t, large.ID)
		require.Equal(t, product.ID, large.ProductID)
		require.Equal(t, "IDR", large.Currency)
		require.Equal(t, "active", large.Status)
		require.Equal(t, catalogue.User.ID, large.CreatedBy)
	})

	t.Run("rejects duplicate SKU without creating another variant or audit log", func(t *testing.T) {
		variantsBefore := testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE product_id = $1`, product.ID)
		auditLogsBefore := testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM audit_logs WHERE actor_id = $1`, catalogue.User.ID)
		response := catalogue.Request(t, http.MethodPost, variantsURL, `{"name":"Duplicate","price":15000,"stock":8,"sku":"coffee-large"}`)
		testutil.RequireErrorResponse(t, response, http.StatusConflict, "CONFLICT")
		require.Equal(t, variantsBefore, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE product_id = $1`, product.ID))
		require.Equal(t, auditLogsBefore, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM audit_logs WHERE actor_id = $1`, catalogue.User.ID))
		require.Equal(t, 1, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE organization_id = $1 AND sku = $2`, catalogue.Organization.ID, "coffee-large"))
	})
}

func TestVariantList(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	largeVariant := fixture.NewProductVariant(t, catalogue, catalogue.Organization.ID, product.ID, "Large", "coffee-large")
	deletedVariant := fixture.NewProductVariant(t, catalogue, catalogue.Organization.ID, product.ID, "Seasonal", "coffee-seasonal")
	otherProduct := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Tea")

	// The list route should hide soft-deleted variants and variants from another product.
	response := catalogue.Request(t, http.MethodDelete, "/v1/products/"+product.ID+"/variants/"+deletedVariant.ID+"/", "")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)

	t.Run("lists only active variants for the requested product", func(t *testing.T) {
		variantsURL := "/v1/products/" + product.ID + "/variants/"
		response := catalogue.Request(t, http.MethodGet, variantsURL, "")
		require.Equal(t, http.StatusOK, response.StatusCode)

		var variants []fixture.ProductVariant
		testutil.DecodeData(t, response, &variants)
		require.Len(t, variants, 2)
		variantIDs := []string{variants[0].ID, variants[1].ID}
		require.Contains(t, variantIDs, product.Variants[0].ID)
		require.Contains(t, variantIDs, largeVariant.ID)
		require.NotContains(t, variantIDs, deletedVariant.ID)
		require.NotContains(t, variantIDs, otherProduct.Variants[0].ID)
	})

	t.Run("does not return variants from another organization", func(t *testing.T) {
		otherOrganization := fixture.NewOrganization(t, catalogue, "Other organization", "other-variant-list")
		foreignProduct := fixture.NewProduct(t, catalogue, otherOrganization.ID, "Foreign coffee")
		variantsURL := "/v1/products/" + foreignProduct.ID + "/variants/"

		response := catalogue.Request(t, http.MethodGet, variantsURL, "")
		require.Equal(t, http.StatusOK, response.StatusCode)
		var variants []fixture.ProductVariant
		testutil.DecodeData(t, response, &variants)
		require.Empty(t, variants)
	})
}

func TestVariantGet(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	variant := fixture.NewProductVariant(t, catalogue, catalogue.Organization.ID, product.ID, "Large", "coffee-large")
	deletedVariant := fixture.NewProductVariant(t, catalogue, catalogue.Organization.ID, product.ID, "Seasonal", "coffee-seasonal")
	otherProduct := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Tea")
	otherOrganization := fixture.NewOrganization(t, catalogue, "Other organization", "other-variant-get")
	foreignProduct := fixture.NewProduct(t, catalogue, otherOrganization.ID, "Foreign coffee")
	foreignVariant := fixture.NewProductVariant(t, catalogue, otherOrganization.ID, foreignProduct.ID, "Small", "foreign-small")

	response := catalogue.Request(t, http.MethodDelete, "/v1/products/"+product.ID+"/variants/"+deletedVariant.ID+"/", "")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)

	t.Run("returns the requested variant", func(t *testing.T) {
		variantURL := "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"
		response := catalogue.Request(t, http.MethodGet, variantURL, "")
		require.Equal(t, http.StatusOK, response.StatusCode)

		var fetched fixture.ProductVariant
		testutil.DecodeData(t, response, &fetched)
		require.Equal(t, variant.ID, fetched.ID)
	})

	t.Run("hides missing, deleted, mismatched, and foreign variants", func(t *testing.T) {
		for _, route := range []string{
			"/v1/products/" + product.ID + "/variants/00000000-0000-0000-0000-000000000001/",
			"/v1/products/" + product.ID + "/variants/" + deletedVariant.ID + "/",
			"/v1/products/" + otherProduct.ID + "/variants/" + variant.ID + "/",
			"/v1/products/" + foreignProduct.ID + "/variants/" + foreignVariant.ID + "/",
		} {
			response := catalogue.Request(t, http.MethodGet, route, "")
			testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		}
	})
}

func TestVariantUpdate(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	variant := fixture.NewProductVariant(t, catalogue, catalogue.Organization.ID, product.ID, "Large", "coffee-large")
	otherProduct := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Tea")
	variantURL := "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"

	t.Run("rejects invalid input without changing the variant", func(t *testing.T) {
		for _, invalid := range []struct {
			name string
			body string
		}{
			{name: "missing fields", body: `{"name":"Changed"}`},
			{name: "negative price", body: `{"name":"Changed","price":-1,"stock":1,"sku":"coffee-large-v2","status":"active"}`},
			{name: "invalid status", body: `{"name":"Changed","price":1,"stock":1,"sku":"coffee-large-v2","status":"archived"}`},
		} {
			t.Run(invalid.name, func(t *testing.T) {
				response := catalogue.Request(t, http.MethodPatch, variantURL, invalid.body)
				testutil.RequireErrorResponse(t, response, http.StatusBadRequest, "BAD_REQUEST")
			})
		}

		var storedVariant struct {
			Name string `db:"name"`
			SKU  string `db:"sku"`
		}
		require.NoError(t, catalogue.DB.Get(&storedVariant, `SELECT name, sku FROM product_variants WHERE id = $1`, variant.ID))
		require.Equal(t, "Large", storedVariant.Name)
		require.Equal(t, "coffee-large", storedVariant.SKU)
	})

	t.Run("rejects SKU conflicts without changing the variant", func(t *testing.T) {
		body := `{"name":"Should not persist","price":1,"currency":"IDR","stock":1,"sku":"coffee","status":"active"}`
		response := catalogue.Request(t, http.MethodPatch, variantURL, body)
		testutil.RequireErrorResponse(t, response, http.StatusConflict, "CONFLICT")

		var storedVariant struct {
			Name string `db:"name"`
			SKU  string `db:"sku"`
		}
		require.NoError(t, catalogue.DB.Get(&storedVariant, `SELECT name, sku FROM product_variants WHERE id = $1`, variant.ID))
		require.Equal(t, "Large", storedVariant.Name)
		require.Equal(t, "coffee-large", storedVariant.SKU)
	})

	t.Run("updates the variant", func(t *testing.T) {
		body := `{"name":"Large updated","price":17500,"currency":"USD","stock":4,"sku":"coffee-large-v2","status":"inactive"}`
		response := catalogue.Request(t, http.MethodPatch, variantURL, body)
		require.Equal(t, http.StatusOK, response.StatusCode)

		var updated fixture.ProductVariant
		testutil.DecodeData(t, response, &updated)
		require.Equal(t, "Large updated", updated.Name)
		require.Equal(t, int64(17500), updated.Price)
		require.Equal(t, "USD", updated.Currency)
		require.Equal(t, 4, updated.Stock)
		require.Equal(t, "coffee-large-v2", updated.SKU)
		require.Equal(t, "inactive", updated.Status)
	})

	t.Run("rejects missing and mismatched variant IDs", func(t *testing.T) {
		for _, route := range []string{
			"/v1/products/" + otherProduct.ID + "/variants/" + variant.ID + "/",
			"/v1/products/" + product.ID + "/variants/00000000-0000-0000-0000-000000000001/",
		} {
			response := catalogue.Request(t, http.MethodPatch, route, `{"name":"Changed","price":1,"stock":1,"sku":"missing","status":"active"}`)
			testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		}
	})
}

func TestVariantDelete(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	variant := fixture.NewProductVariant(t, catalogue, catalogue.Organization.ID, product.ID, "Large", "coffee-large")
	otherProduct := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Tea")
	variantURL := "/v1/products/" + product.ID + "/variants/" + variant.ID + "/"

	t.Run("does not delete a variant through the wrong product", func(t *testing.T) {
		wrongProductURL := "/v1/products/" + otherProduct.ID + "/variants/" + variant.ID + "/"
		response := catalogue.Request(t, http.MethodDelete, wrongProductURL, "")
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		require.Equal(t, 1, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE id = $1 AND deleted_at IS NULL`, variant.ID))
	})

	t.Run("soft deletes the variant", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodDelete, variantURL, "")
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		var deletedAt sql.NullTime
		require.NoError(t, catalogue.DB.Get(&deletedAt, `SELECT deleted_at FROM product_variants WHERE id = $1`, variant.ID))
		require.True(t, deletedAt.Valid)
	})

	t.Run("returns not found for repeated and missing deletes", func(t *testing.T) {
		for _, route := range []string{
			variantURL,
			"/v1/products/" + product.ID + "/variants/00000000-0000-0000-0000-000000000001/",
		} {
			response := catalogue.Request(t, http.MethodDelete, route, "")
			testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		}
	})
}

func TestVariantPermanentDelete(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	variant := fixture.NewProductVariant(t, catalogue, catalogue.Organization.ID, product.ID, "Large", "coffee-large")
	variantURL := "/v1/products/" + product.ID + "/variants/" + variant.ID

	t.Run("rejects permanent deletion of an active variant", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodDelete, variantURL+"/permanent", "")
		testutil.RequireErrorResponse(t, response, http.StatusConflict, "CONFLICT")
	})

	t.Run("removes a soft-deleted variant", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodDelete, variantURL+"/", "")
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		response = catalogue.Request(t, http.MethodDelete, variantURL+"/permanent", "")
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)
		require.Equal(t, 0, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE id = $1`, variant.ID))
	})

	t.Run("returns not found after permanent deletion", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodDelete, variantURL+"/permanent", "")
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		response = catalogue.Request(t, http.MethodDelete, "/v1/products/"+product.ID+"/variants/00000000-0000-0000-0000-000000000001/permanent", "")
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
	})
}
