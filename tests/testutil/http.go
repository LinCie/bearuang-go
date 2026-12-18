package testutil

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"bearuang/internal/platform/httpx"

	"github.com/stretchr/testify/require"
)

func PostJSON(t *testing.T, client *http.Client, url string, body []byte) *http.Response {
	t.Helper()
	return DoJSON(t, client, http.MethodPost, url, body, nil, "")
}

func DoJSON(t *testing.T, client *http.Client, method, url string, body []byte, cookie *http.Cookie, organizationID string) *http.Response {
	t.Helper()

	request, err := http.NewRequest(method, url, bytes.NewReader(body))
	require.NoError(t, err)
	if len(body) > 0 {
		request.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	if organizationID != "" {
		request.Header.Set("X-Organization-ID", organizationID)
	}

	response, err := client.Do(request)
	require.NoError(t, err)
	return response
}

func DecodeData[T any](t *testing.T, response *http.Response, destination *T) {
	t.Helper()
	defer response.Body.Close()

	var envelope httpx.DataResponse[json.RawMessage]
	require.NoError(t, json.NewDecoder(response.Body).Decode(&envelope))
	require.NoError(t, json.Unmarshal(envelope.Data, destination))
}

func RequireErrorResponse(t *testing.T, response *http.Response, status int, code string) {
	t.Helper()
	defer response.Body.Close()

	require.Equal(t, status, response.StatusCode)
	var result httpx.ErrorResponse
	require.NoError(t, json.NewDecoder(response.Body).Decode(&result))
	require.Equal(t, code, result.Code)
}

func CloseResponse(t *testing.T, response *http.Response) {
	t.Helper()
	require.NoError(t, response.Body.Close())
}

func SessionCookie(t *testing.T, response *http.Response) *http.Cookie {
	t.Helper()

	for _, cookie := range response.Cookies() {
		if cookie.Name == "__Host-session" {
			return cookie
		}
	}
	t.Fatal("response did not set a session cookie")
	return nil
}
