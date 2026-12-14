package pagination

import (
	"errors"
	"net/url"
	"strconv"
)

const (
	DefaultLimit  = 20
	DefaultOffset = 0
	MaxLimit      = 100
)

type Params struct {
	Limit  int
	Offset int
}

type Result[T any] struct {
	Data  []T
	Total int64
}

func Parse(values url.Values) (Params, error) {
	params := Params{Limit: DefaultLimit, Offset: DefaultOffset}
	if values.Has("limit") {
		limit, err := strconv.Atoi(values.Get("limit"))
		if err != nil || limit < 1 || limit > MaxLimit {
			return Params{}, errors.New("limit must be an integer between 1 and 100")
		}
		params.Limit = limit
	}
	if values.Has("offset") {
		offset, err := strconv.Atoi(values.Get("offset"))
		if err != nil || offset < 0 {
			return Params{}, errors.New("offset must be a non-negative integer")
		}
		params.Offset = offset
	}
	return params, nil
}
