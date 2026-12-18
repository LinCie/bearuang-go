package organization

import "bearuang/internal/domain"

type CreateOrganizationRequest struct {
	Name string `json:"name" validate:"required"`
	Slug string `json:"slug" validate:"required"`
}

func (r CreateOrganizationRequest) ToDomain() domain.Organization {
	return domain.Organization{Name: r.Name, Slug: r.Slug}
}

type UpdateOrganizationRequest struct {
	Name string `json:"name" validate:"required"`
	Slug string `json:"slug" validate:"required"`
}

func (r UpdateOrganizationRequest) ToDomain() domain.Organization {
	return domain.Organization{Name: r.Name, Slug: r.Slug}
}

type OrganizationResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

func ToResponse(org domain.Organization) OrganizationResponse {
	return OrganizationResponse{ID: org.ID, Name: org.Name, Slug: org.Slug}
}
