package fixture

import (
	"encoding/json"
	"net/http"
	"testing"

	"bearuang/tests/testutil"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

type Catalogue struct {
	ServerURL    string
	Client       *http.Client
	DB           *sqlx.DB
	User         RegisteredUser
	Organization Organization
}

type Organization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type Product struct {
	ID             string           `json:"id"`
	OrganizationID string           `json:"organization_id"`
	Name           string           `json:"name"`
	Status         string           `json:"status"`
	CreatedBy      string           `json:"created_by"`
	Variants       []ProductVariant `json:"variants"`
}

type ProductVariant struct {
	ID        string `json:"id"`
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Price     int64  `json:"price"`
	Currency  string `json:"currency"`
	Stock     int    `json:"stock"`
	SKU       string `json:"sku"`
	Status    string `json:"status"`
	CreatedBy string `json:"created_by"`
}

func (catalogue Catalogue) Request(t *testing.T, method, path, body string) *http.Response {
	t.Helper()

	return testutil.DoJSON(
		t,
		catalogue.Client,
		method,
		catalogue.ServerURL+path,
		[]byte(body),
		catalogue.User.SessionCookie,
		catalogue.Organization.ID,
	)
}

func NewCatalogue(t *testing.T) Catalogue {
	t.Helper()

	server, db := testutil.NewTestServer(t)
	client := server.Client()
	user := NewRegisteredUser(t, client, server.URL)

	catalogue := Catalogue{
		ServerURL: server.URL,
		Client:    client,
		DB:        db,
		User:      user,
	}
	catalogue.Organization = NewOrganization(t, catalogue, "Catalogue Integration", "catalogue-integration")
	return catalogue
}

func NewOrganization(t *testing.T, catalogue Catalogue, name, slug string) Organization {
	t.Helper()

	body, err := json.Marshal(struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}{Name: name, Slug: slug})
	require.NoError(t, err)

	response := testutil.DoJSON(t, catalogue.Client, http.MethodPost, catalogue.ServerURL+"/v1/organizations/", body, catalogue.User.SessionCookie, "")
	require.Equal(t, http.StatusCreated, response.StatusCode)

	var organization Organization
	testutil.DecodeData(t, response, &organization)
	require.NotEmpty(t, organization.ID)
	return organization
}

func NewProduct(t *testing.T, catalogue Catalogue, organizationID, name string) Product {
	t.Helper()

	body, err := json.Marshal(struct {
		Name string `json:"name"`
	}{Name: name})
	require.NoError(t, err)

	response := testutil.DoJSON(t, catalogue.Client, http.MethodPost, catalogue.ServerURL+"/v1/products/", body, catalogue.User.SessionCookie, organizationID)
	require.Equal(t, http.StatusCreated, response.StatusCode)

	var product Product
	testutil.DecodeData(t, response, &product)
	require.NotEmpty(t, product.ID)
	return product
}

func NewProductVariant(t *testing.T, catalogue Catalogue, organizationID, productID, name, sku string) ProductVariant {
	t.Helper()

	body, err := json.Marshal(struct {
		Name     string `json:"name"`
		Price    int64  `json:"price"`
		Currency string `json:"currency"`
		Stock    int    `json:"stock"`
		SKU      string `json:"sku"`
		Status   string `json:"status"`
	}{
		Name:     name,
		Price:    1000,
		Currency: "IDR",
		Stock:    5,
		SKU:      sku,
		Status:   "active",
	})
	require.NoError(t, err)

	url := catalogue.ServerURL + "/v1/products/" + productID + "/variants/"
	response := testutil.DoJSON(t, catalogue.Client, http.MethodPost, url, body, catalogue.User.SessionCookie, organizationID)
	require.Equal(t, http.StatusCreated, response.StatusCode)

	var variant ProductVariant
	testutil.DecodeData(t, response, &variant)
	require.NotEmpty(t, variant.ID)
	return variant
}
