package fixture

import "bearuang/internal/domain"

func ProductInput(orgID, principalID, name string, status domain.CatalogueStatus) domain.Product {
	return domain.Product{OrganizationID: orgID, Name: name, Status: status, CreatedBy: principalID}
}

func VariantInput(orgID, productID, principalID string) domain.ProductVariant {
	v := NamedVariantInput(orgID, productID, principalID, "Large", "coffee-large")
	v.Price, v.Stock = 15000, 10
	return v
}

func NamedVariantInput(orgID, productID, principalID, name, sku string) domain.ProductVariant {
	return domain.ProductVariant{
		OrganizationID: orgID,
		ProductID:      productID,
		Name:           name,
		Price:          10000,
		Currency:       "IDR",
		Stock:          5,
		SKU:            sku,
		Status:         domain.CatalogueStatusActive,
		CreatedBy:      principalID,
	}
}
