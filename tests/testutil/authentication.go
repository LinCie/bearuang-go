package testutil

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	testDisplayName = "Integration User"
	testEmail       = "integration@example.com"
	testPassword    = "correct horse battery staple"
)

type RegisteredUser struct {
	ID            string
	DisplayName   string
	Email         string
	Password      string
	SessionCookie *http.Cookie
}

func NewRegisteredUser(t *testing.T, client *http.Client, serverURL string) RegisteredUser {
	t.Helper()

	requestBody := struct {
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		Password    string `json:"password"`
	}{
		DisplayName: testDisplayName,
		Email:       testEmail,
		Password:    testPassword,
	}
	body, err := json.Marshal(requestBody)
	require.NoError(t, err)

	request, err := http.NewRequest(http.MethodPost, serverURL+"/v1/auth/register", bytes.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")

	response, err := client.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)

	var result struct {
		Data struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Email       string `json:"email"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(response.Body).Decode(&result))
	require.NoError(t, response.Body.Close())
	require.NotEmpty(t, result.Data.ID)
	require.Equal(t, testDisplayName, result.Data.DisplayName)
	require.Equal(t, testEmail, result.Data.Email)

	var sessionCookie *http.Cookie
	for _, cookie := range response.Cookies() {
		if cookie.Name == "__Host-session" {
			sessionCookie = cookie
			break
		}
	}
	require.NotNil(t, sessionCookie, "registration response must set a session cookie")

	return RegisteredUser{
		ID:            result.Data.ID,
		DisplayName:   result.Data.DisplayName,
		Email:         result.Data.Email,
		Password:      testPassword,
		SessionCookie: sessionCookie,
	}
}
