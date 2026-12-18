package authentication

import "bearuang/internal/domain"

type UserResponse struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

func ToResponse(user domain.User) UserResponse {
	return UserResponse{ID: user.ID, DisplayName: user.DisplayName, Email: user.Email}
}

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type RegisterRequest struct {
	DisplayName string `json:"display_name" validate:"required"`
	Email       string `json:"email" validate:"required,email"`
	Password    string `json:"password" validate:"required"`
}

func (r RegisterRequest) ToDomain() domain.User {
	return domain.User{DisplayName: r.DisplayName, Email: r.Email}
}
