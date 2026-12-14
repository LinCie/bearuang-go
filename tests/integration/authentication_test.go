//go:build integration

package integration

import (
	"net/http"
	"testing"

	"bearuang/tests/testutil"

	"github.com/stretchr/testify/require"
)

func TestAuthentication_Register(t *testing.T) {
	t.Run("registers user and issues session cookie", func(t *testing.T) {
		server, _ := testutil.NewTestServer(t)
		client := server.Client()

		body := []byte(`{"display_name":"Integration User","email":"integration@example.com","password":"correct horse battery staple"}`)
		response := testutil.PostJSON(t, client, server.URL+"/v1/auth/register", body)
		require.Equal(t, http.StatusOK, response.StatusCode)

		cookie := testutil.SessionCookie(t, response)
		require.NotEmpty(t, cookie.Value)

		var registeredUser struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Email       string `json:"email"`
		}
		testutil.DecodeData(t, response, &registeredUser)
		require.NotEmpty(t, registeredUser.ID)
		require.Equal(t, "Integration User", registeredUser.DisplayName)
		require.Equal(t, "integration@example.com", registeredUser.Email)
	})
}

func TestAuthentication_Login(t *testing.T) {
	t.Run("logs in registered user and issues a new session cookie", func(t *testing.T) {
		server, _ := testutil.NewTestServer(t)
		client := server.Client()
		registeredUser := testutil.NewRegisteredUser(t, client, server.URL)

		loginBody := []byte(`{"email":"integration@example.com","password":"correct horse battery staple"}`)
		response := testutil.PostJSON(t, client, server.URL+"/v1/auth/login", loginBody)
		require.Equal(t, http.StatusOK, response.StatusCode)

		loginCookie := testutil.SessionCookie(t, response)
		require.NotEmpty(t, loginCookie.Value)
		require.NotEqual(t, registeredUser.SessionCookie.Value, loginCookie.Value)

		var loggedInUser struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Email       string `json:"email"`
		}
		testutil.DecodeData(t, response, &loggedInUser)
		require.Equal(t, registeredUser.ID, loggedInUser.ID)
		require.Equal(t, registeredUser.DisplayName, loggedInUser.DisplayName)
		require.Equal(t, registeredUser.Email, loggedInUser.Email)

		request, err := http.NewRequest(http.MethodGet, server.URL+"/v1/organizations/", nil)
		require.NoError(t, err)
		request.AddCookie(loginCookie)

		protectedResponse, err := client.Do(request)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, protectedResponse.StatusCode)
		testutil.CloseResponse(t, protectedResponse)
	})
}
