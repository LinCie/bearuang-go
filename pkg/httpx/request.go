package httpx

import (
	"encoding/json/v2"
	"fmt"
	"io"

	"github.com/go-playground/validator/v10"
)

var validate = validator.New(
	validator.WithRequiredStructEnabled(),
)

func DecodeJSON[T any](r io.Reader) (T, error) {
	var data T

	err := json.UnmarshalRead(
		r,
		&data,
		json.RejectUnknownMembers(true),
	)
	if err != nil {
		return data, fmt.Errorf("decode json: %w", err)
	}

	if err := validate.Struct(data); err != nil {
		return data, fmt.Errorf("decode json: %w", err)
	}

	return data, nil
}
