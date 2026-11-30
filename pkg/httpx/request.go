package httpx

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
)

var validate = func() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(field reflect.StructField) string {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			return field.Name
		}
		return name
	})
	return v
}()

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
		if validationErrors, ok := err.(validator.ValidationErrors); ok {
			messages := make([]string, 0, len(validationErrors))
			for _, fieldError := range validationErrors {
				messages = append(messages, validationMessage(fieldError))
			}
			return data, fmt.Errorf("decode json: %s", strings.Join(messages, "; "))
		}
		return data, fmt.Errorf("decode json: %w", err)
	}

	return data, nil
}

func validationMessage(fieldError validator.FieldError) string {
	field := strings.ReplaceAll(fieldError.Field(), "_", " ")
	if field != "" {
		field = strings.ToUpper(field[:1]) + field[1:]
	}

	switch fieldError.Tag() {
	case "required", "required_if", "required_unless", "required_with", "required_with_all", "required_without", "required_without_all":
		return fmt.Sprintf("%s is required", field)
	case "email":
		return fmt.Sprintf("%s must be a valid email address", field)
	case "url", "http_url", "https_url":
		return fmt.Sprintf("%s must be a valid URL", field)
	case "uri":
		return fmt.Sprintf("%s must be a valid URI", field)
	case "uuid", "uuid3", "uuid4", "uuid5", "uuid_rfc4122":
		return fmt.Sprintf("%s must be a valid UUID", field)
	case "ip", "ipv4", "ipv6":
		return fmt.Sprintf("%s must be a valid IP address", field)
	case "datetime":
		return fmt.Sprintf("%s must be a valid date and time", field)
	case "min", "gte":
		return fmt.Sprintf("%s must be at least %s", field, validationLimit(fieldError))
	case "max", "lte":
		return fmt.Sprintf("%s must be no more than %s", field, validationLimit(fieldError))
	case "gt":
		return fmt.Sprintf("%s must be greater than %s", field, validationLimit(fieldError))
	case "lt":
		return fmt.Sprintf("%s must be less than %s", field, validationLimit(fieldError))
	case "len":
		return fmt.Sprintf("%s must be exactly %s", field, validationLimit(fieldError))
	case "oneof", "oneofci":
		return fmt.Sprintf("%s must be one of the allowed values", field)
	case "eq":
		return fmt.Sprintf("%s must match the expected value", field)
	case "ne":
		return fmt.Sprintf("%s must differ from the expected value", field)
	case "contains", "containsany", "containsrune":
		return fmt.Sprintf("%s must contain the required text", field)
	case "excludes", "excludesall", "excludesrune":
		return fmt.Sprintf("%s must not contain the disallowed text", field)
	case "startswith":
		return fmt.Sprintf("%s must start with the required text", field)
	case "endswith":
		return fmt.Sprintf("%s must end with the required text", field)
	case "alpha", "alphaunicode":
		return fmt.Sprintf("%s may only contain letters", field)
	case "alphanum", "alphanumunicode":
		return fmt.Sprintf("%s may only contain letters and numbers", field)
	case "numeric", "number":
		return fmt.Sprintf("%s must be a number", field)
	case "boolean":
		return fmt.Sprintf("%s must be true or false", field)
	case "unique":
		return fmt.Sprintf("%s must contain unique values", field)
	case "eqfield", "eqcsfield":
		return fmt.Sprintf("%s must match the related field", field)
	case "nefield", "necsfield":
		return fmt.Sprintf("%s must differ from the related field", field)
	case "gtfield", "gtcsfield":
		return fmt.Sprintf("%s must be greater than the related field", field)
	case "gtefield", "gtecsfield":
		return fmt.Sprintf("%s must be at least the related field", field)
	case "ltfield", "ltcsfield":
		return fmt.Sprintf("%s must be less than the related field", field)
	case "ltefield", "ltecsfield":
		return fmt.Sprintf("%s must be no more than the related field", field)
	case "excluded_if", "excluded_unless", "excluded_with", "excluded_with_all", "excluded_without", "excluded_without_all":
		return fmt.Sprintf("%s must not be provided", field)
	default:
		return fmt.Sprintf("%s is invalid", field)
	}
}

func validationLimit(fieldError validator.FieldError) string {
	limit := fieldError.Param()
	switch fieldError.Kind() {
	case reflect.String:
		return limit + " characters"
	case reflect.Array, reflect.Slice, reflect.Map:
		return limit + " items"
	default:
		return limit
	}
}
