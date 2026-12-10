package testutil

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func PostJSON(t *testing.T, client *http.Client, url string, body []byte) *http.Response {
	t.Helper()

	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")

	response, err := client.Do(request)
	require.NoError(t, err)
	return response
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
