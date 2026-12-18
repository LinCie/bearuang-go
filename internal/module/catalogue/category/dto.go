package category

import (
	"encoding/json"

	"bearuang/internal/domain"
)

type CreateRequest struct {
	Name     string  `json:"name" validate:"required"`
	ParentID *string `json:"parent_id"`
}

type UpdateRequest struct {
	Name     string          `json:"name" validate:"required"`
	ParentID json.RawMessage `json:"parent_id"`
}

type CategoryResponse struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentID *string `json:"parent_id"`
}

func responseFor(category domain.Category) CategoryResponse {
	return CategoryResponse{
		ID:       category.ID,
		Name:     category.Name,
		ParentID: category.ParentID,
	}
}
