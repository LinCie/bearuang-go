package httpx

import "bearuang/internal/pagination"

type DataResponse[T any] struct {
	Data T `json:"data"`
}

type DataWithPaginationResponse[T any] struct {
	Data       []T                 `json:"data"`
	Pagination pagination.Metadata `json:"pagination"`
}

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
