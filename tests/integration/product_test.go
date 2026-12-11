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

func TestProductCreate(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	productsURL := "/v1/products/"

	t.Run("creates a product with a default variant", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodPost, productsURL, `{"name":"Latte"}`)
		require.Equal(t, http.StatusCreated, response.StatusCode)

		var product fixture.Product
		testutil.DecodeData(t, response, &product)
		require.NotEmpty(t, product.ID)
		require.Equal(t, catalogue.Organization.ID, product.OrganizationID)
		require.Equal(t, "Latte", product.Name)
		require.Equal(t, "active", product.Status)
		require.Equal(t, catalogue.User.ID, product.CreatedBy)
		require.Len(t, product.Variants, 1)
		require.Equal(t, product.ID, product.Variants[0].ProductID)
		require.Equal(t, "latte", product.Variants[0].SKU)
		require.Equal(t, "IDR", product.Variants[0].Currency)
		require.Equal(t, "active", product.Variants[0].Status)
	})

	t.Run("creates explicit variants", func(t *testing.T) {
		body := `{
			"name":"Tea",
			"status":"inactive",
			"variants":[
				{"name":"Hot","price":12000,"stock":2,"sku":"tea-hot"},
				{"name":"Iced","price":13000,"currency":"USD","stock":3,"sku":"tea-iced","status":"inactive"}
			]
		}`
		response := catalogue.Request(t, http.MethodPost, productsURL, body)
		require.Equal(t, http.StatusCreated, response.StatusCode)

		var product fixture.Product
		testutil.DecodeData(t, response, &product)
		require.Equal(t, "inactive", product.Status)
		require.Len(t, product.Variants, 2)
		require.Equal(t, "IDR", product.Variants[0].Currency)
		require.Equal(t, "active", product.Variants[0].Status)
		require.Equal(t, "USD", product.Variants[1].Currency)
		require.Equal(t, "inactive", product.Variants[1].Status)
	})

	t.Run("rejects invalid input without writing rows", func(t *testing.T) {
		productsBefore := testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM products WHERE organization_id = $1`, catalogue.Organization.ID)
		variantsBefore := testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE organization_id = $1`, catalogue.Organization.ID)

		for _, invalid := range []struct {
			name string
			body string
		}{
			{name: "missing name", body: `{}`},
			{name: "invalid status", body: `{"name":"Invalid","status":"archived"}`},
			{name: "negative variant price", body: `{"name":"Invalid","variants":[{"name":"Small","price":-1,"stock":0,"sku":"invalid-price"}]}`},
			{name: "negative variant stock", body: `{"name":"Invalid","variants":[{"name":"Small","price":0,"stock":-1,"sku":"invalid-stock"}]}`},
			{name: "unknown field", body: `{"name":"Invalid","unexpected":true}`},
		} {
			t.Run(invalid.name, func(t *testing.T) {
				response := catalogue.Request(t, http.MethodPost, productsURL, invalid.body)
				testutil.RequireErrorResponse(t, response, http.StatusBadRequest, "BAD_REQUEST")
				require.Equal(t, productsBefore, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM products WHERE organization_id = $1`, catalogue.Organization.ID))
				require.Equal(t, variantsBefore, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE organization_id = $1`, catalogue.Organization.ID))
			})
		}
	})

	t.Run("rolls back product, variants, and audit logs on SKU conflict", func(t *testing.T) {
		productsBefore := testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM products WHERE organization_id = $1`, catalogue.Organization.ID)
		variantsBefore := testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE organization_id = $1`, catalogue.Organization.ID)
		auditLogsBefore := testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM audit_logs WHERE actor_id = $1`, catalogue.User.ID)
		body := `{
			"name":"Rollback product",
			"variants":[
				{"name":"First","price":1,"stock":1,"sku":"rollback-first"},
				{"name":"Duplicate","price":1,"stock":1,"sku":"latte"}
			]
		}`

		response := catalogue.Request(t, http.MethodPost, productsURL, body)
		testutil.RequireErrorResponse(t, response, http.StatusConflict, "CONFLICT")

		require.Equal(t, productsBefore, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM products WHERE organization_id = $1`, catalogue.Organization.ID))
		require.Equal(t, variantsBefore, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE organization_id = $1`, catalogue.Organization.ID))
		require.Equal(t, auditLogsBefore, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM audit_logs WHERE actor_id = $1`, catalogue.User.ID))
		require.Equal(t, 0, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE organization_id = $1 AND sku = $2`, catalogue.Organization.ID, "rollback-first"))
	})
}

func TestProductList(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	firstProduct := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "First product")
	secondProduct := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Second product")
	deletedProduct := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Deleted product")
	otherOrganization := fixture.NewOrganization(t, catalogue, "Other organization", "other-catalogue")
	otherProduct := fixture.NewProduct(t, catalogue, otherOrganization.ID, "Other organization product")

	// Exclude both soft-deleted products and products owned by another organization.
	response := catalogue.Request(t, http.MethodDelete, "/v1/products/"+deletedProduct.ID+"/", "")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)

	response = catalogue.Request(t, http.MethodGet, "/v1/products/", "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var products []fixture.Product
	testutil.DecodeData(t, response, &products)
	require.Len(t, products, 2)

	productIDs := []string{products[0].ID, products[1].ID}
	require.Contains(t, productIDs, firstProduct.ID)
	require.Contains(t, productIDs, secondProduct.ID)
	require.NotContains(t, productIDs, deletedProduct.ID)
	require.NotContains(t, productIDs, otherProduct.ID)
}

func TestProductGet(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	deletedProduct := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Deleted coffee")
	otherOrganization := fixture.NewOrganization(t, catalogue, "Other organization", "other-product-get")
	otherProduct := fixture.NewProduct(t, catalogue, otherOrganization.ID, "Foreign coffee")

	response := catalogue.Request(t, http.MethodDelete, "/v1/products/"+deletedProduct.ID+"/", "")
	require.Equal(t, http.StatusNoContent, response.StatusCode)
	testutil.CloseResponse(t, response)

	t.Run("returns product and its variants", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodGet, "/v1/products/"+product.ID+"/", "")
		require.Equal(t, http.StatusOK, response.StatusCode)

		var fetched fixture.Product
		testutil.DecodeData(t, response, &fetched)
		require.Equal(t, product.ID, fetched.ID)
		require.Len(t, fetched.Variants, 1)
	})

	t.Run("hides missing, deleted, and foreign products", func(t *testing.T) {
		for _, productID := range []string{
			otherProduct.ID,
			deletedProduct.ID,
			"00000000-0000-0000-0000-000000000001",
		} {
			response := catalogue.Request(t, http.MethodGet, "/v1/products/"+productID+"/", "")
			testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		}
	})
}

func TestProductUpdate(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	otherOrganization := fixture.NewOrganization(t, catalogue, "Other organization", "other-product-update")
	otherProduct := fixture.NewProduct(t, catalogue, otherOrganization.ID, "Foreign coffee")
	productURL := "/v1/products/" + product.ID + "/"

	t.Run("rejects invalid input without changing the product", func(t *testing.T) {
		for _, invalid := range []struct {
			name string
			body string
		}{
			{name: "missing status", body: `{"name":"Changed"}`},
			{name: "invalid status", body: `{"name":"Changed","status":"archived"}`},
		} {
			t.Run(invalid.name, func(t *testing.T) {
				response := catalogue.Request(t, http.MethodPatch, productURL, invalid.body)
				testutil.RequireErrorResponse(t, response, http.StatusBadRequest, "BAD_REQUEST")
			})
		}

		var storedProduct struct {
			Name   string `db:"name"`
			Status string `db:"status"`
		}
		require.NoError(t, catalogue.DB.Get(&storedProduct, `SELECT name, status FROM products WHERE id = $1`, product.ID))
		require.Equal(t, "Coffee", storedProduct.Name)
		require.Equal(t, "active", storedProduct.Status)
	})

	t.Run("updates the product", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodPatch, productURL, `{"name":"Coffee updated","status":"inactive"}`)
		require.Equal(t, http.StatusOK, response.StatusCode)

		var updatedProduct fixture.Product
		testutil.DecodeData(t, response, &updatedProduct)
		require.Equal(t, "Coffee updated", updatedProduct.Name)
		require.Equal(t, "inactive", updatedProduct.Status)
	})

	t.Run("rejects missing and foreign product IDs", func(t *testing.T) {
		for _, route := range []string{
			"/v1/products/" + otherProduct.ID + "/",
			"/v1/products/00000000-0000-0000-0000-000000000001/",
		} {
			response := catalogue.Request(t, http.MethodPatch, route, `{"name":"Changed","status":"active"}`)
			testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		}
	})
}

func TestProductDelete(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	productURL := "/v1/products/" + product.ID + "/"

	t.Run("soft deletes product and variants", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodDelete, productURL, "")
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		var deletedAt sql.NullTime
		require.NoError(t, catalogue.DB.Get(&deletedAt, `SELECT deleted_at FROM products WHERE id = $1`, product.ID))
		require.True(t, deletedAt.Valid)
		require.Equal(t, 0, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE product_id = $1 AND deleted_at IS NULL`, product.ID))
		require.Equal(t, 1, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE product_id = $1 AND deleted_at IS NOT NULL`, product.ID))
	})

	t.Run("returns not found for repeated and missing deletes", func(t *testing.T) {
		for _, route := range []string{
			productURL,
			"/v1/products/00000000-0000-0000-0000-000000000001/",
		} {
			response := catalogue.Request(t, http.MethodDelete, route, "")
			testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		}
	})
}

func TestProductPermanentDelete(t *testing.T) {
	catalogue := fixture.NewCatalogue(t)
	product := fixture.NewProduct(t, catalogue, catalogue.Organization.ID, "Coffee")
	productURL := "/v1/products/" + product.ID

	t.Run("rejects permanent deletion of an active product", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodDelete, productURL+"/permanent", "")
		testutil.RequireErrorResponse(t, response, http.StatusConflict, "CONFLICT")
	})

	t.Run("removes a soft-deleted product and its variants", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodDelete, productURL+"/", "")
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		response = catalogue.Request(t, http.MethodDelete, productURL+"/permanent", "")
		require.Equal(t, http.StatusNoContent, response.StatusCode)
		testutil.CloseResponse(t, response)

		require.Equal(t, 0, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM products WHERE id = $1`, product.ID))
		require.Equal(t, 0, testutil.CountRows(t, catalogue.DB, `SELECT count(*) FROM product_variants WHERE product_id = $1`, product.ID))
	})

	t.Run("returns not found after permanent deletion", func(t *testing.T) {
		response := catalogue.Request(t, http.MethodDelete, productURL+"/permanent", "")
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
		response = catalogue.Request(t, http.MethodDelete, "/v1/products/00000000-0000-0000-0000-000000000001/permanent", "")
		testutil.RequireErrorResponse(t, response, http.StatusNotFound, "NOT_FOUND")
	})
}
