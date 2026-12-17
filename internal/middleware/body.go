package middleware

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"bearuang/internal/platform/httpx"
)

const maxBodyBytes = 1 << 20

func WithMaxBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
		defer body.Close()
		data, err := io.ReadAll(body)
		if err != nil {
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				httpx.RespondError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "request body is too large")
			} else {
				httpx.RespondError(w, http.StatusBadRequest, "BAD_REQUEST", "failed to read request body")
			}
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		next.ServeHTTP(w, r)
	})
}
