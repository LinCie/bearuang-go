package category

import (
	"encoding/json"
	"errors"

	"bearuang/internal/domain"
)

type CreateCategoryRequest struct {
	Name     string  `json:"name" validate:"required"`
	ParentID *string `json:"parent_id"`
}

func (r CreateCategoryRequest) ToDomain() domain.Category {
	return domain.Category{Name: r.Name, ParentID: r.ParentID}
}

type UpdateCategoryRequest struct {
	Name     string          `json:"name" validate:"required"`
	ParentID json.RawMessage `json:"parent_id"`
}

func (r UpdateCategoryRequest) ToDomain() (domain.Category, error) {
	// An explicit null clears the parent; omission is not a valid update.
	if len(r.ParentID) == 0 {
		return domain.Category{}, errors.New("parent_id is required")
	}
	var parentID *string
	if err := json.Unmarshal(r.ParentID, &parentID); err != nil {
		return domain.Category{}, errors.New("parent_id must be a UUID or null")
	}
	return domain.Category{Name: r.Name, ParentID: parentID}, nil
}

type CategoryResponse struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ParentID *string `json:"parent_id"`
}

func ToResponse(category domain.Category) CategoryResponse {
	return CategoryResponse{
		ID:       category.ID,
		Name:     category.Name,
		ParentID: category.ParentID,
	}
}
