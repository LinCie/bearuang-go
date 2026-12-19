package warehouse

import (
	"time"

	"bearuang/internal/domain"
)

type CreateWarehouseRequest struct {
	Name string `json:"name" validate:"required"`
}

func (r CreateWarehouseRequest) ToDomain() domain.Warehouse {
	return domain.Warehouse{Name: r.Name}
}

type UpdateWarehouseRequest struct {
	Name string `json:"name" validate:"required"`
}

func (r UpdateWarehouseRequest) ToDomain() domain.Warehouse {
	return domain.Warehouse{Name: r.Name}
}

type WarehouseResponse struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Name           string    `json:"name"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func ToResponse(w domain.Warehouse) WarehouseResponse {
	return WarehouseResponse{
		ID:             w.ID,
		OrganizationID: w.OrganizationID,
		Name:           w.Name,
		CreatedAt:      w.CreatedAt,
		UpdatedAt:      w.UpdatedAt,
	}
}
