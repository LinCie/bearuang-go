//go:build integration

package integration

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"testing"

	"bearuang/tests/testutil"
	"bearuang/tests/testutil/fixture"

	"github.com/stretchr/testify/require"
)

func TestAuthenticationRegister(t *testing.T) {
	server, db := testutil.NewTestServer(t)
	client := server.Client()

	user := fixture.NewRegisteredUser(t, client, server.URL)
	require.NotEmpty(t, user.SessionCookie.Value)

	var storedUser struct {
		ID           string `db:"id"`
		PasswordHash string `db:"password_hash"`
	}
	require.NoError(t, db.Get(&storedUser, `SELECT id, password_hash FROM users WHERE email = $1`, user.Email))
	require.Equal(t, user.ID, storedUser.ID)
	require.NotEqual(t, user.Password, storedUser.PasswordHash)

	tokenHash := sha256.Sum256([]byte(user.SessionCookie.Value))
	var sessionCount int
	require.NoError(t, db.Get(&sessionCount, `SELECT count(*) FROM sessions WHERE user_id = $1 AND token_hash = $2`, user.ID, tokenHash[:]))
	require.Equal(t, 1, sessionCount)
}

func TestAuthenticationLogin(t *testing.T) {
	server, db := testutil.NewTestServer(t)
	client := server.Client()
	user := fixture.NewRegisteredUser(t, client, server.URL)

	loginBody := []byte(`{"email":"integration@example.com","password":"correct horse battery staple"}`)
	loginResponse := testutil.PostJSON(t, client, server.URL+"/v1/auth/login", loginBody)
	require.Equal(t, http.StatusOK, loginResponse.StatusCode)

	var loginResult struct {
		Data struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(loginResponse.Body).Decode(&loginResult))
	require.NoError(t, loginResponse.Body.Close())
	require.Equal(t, user.ID, loginResult.Data.ID)
	require.Equal(t, user.Email, loginResult.Data.Email)

	loginCookie := testutil.SessionCookie(t, loginResponse)
	require.NotEqual(t, user.SessionCookie.Value, loginCookie.Value)

	tokenHash := sha256.Sum256([]byte(loginCookie.Value))
	var sessionCount int
	require.NoError(t, db.Get(&sessionCount, `SELECT count(*) FROM sessions WHERE user_id = $1 AND token_hash = $2`, user.ID, tokenHash[:]))
	require.Equal(t, 1, sessionCount)

	request, err := http.NewRequest(http.MethodGet, server.URL+"/v1/organizations/", nil)
	require.NoError(t, err)
	request.AddCookie(loginCookie)
	protectedResponse, err := client.Do(request)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, protectedResponse.StatusCode)
	require.NoError(t, protectedResponse.Body.Close())

	for _, credentials := range []struct {
		name   string
		body   string
		status int
	}{
		{
			name:   "unknown email",
			body:   `{"email":"unknown@example.com","password":"correct horse battery staple"}`,
			status: http.StatusUnauthorized,
		},
		{
			name:   "incorrect password",
			body:   `{"email":"integration@example.com","password":"wrong password"}`,
			status: http.StatusUnauthorized,
		},
		{
			name:   "SQL injection in email",
			body:   `{"email":"' OR '1'='1' --","password":"correct horse battery staple"}`,
			status: http.StatusBadRequest,
		},
		{
			name:   "SQL injection in password",
			body:   `{"email":"integration@example.com","password":"' OR '1'='1' --"}`,
			status: http.StatusUnauthorized,
		},
	} {
		t.Run(credentials.name, func(t *testing.T) {
			response := testutil.PostJSON(t, client, server.URL+"/v1/auth/login", []byte(credentials.body))
			require.Equal(t, credentials.status, response.StatusCode)
			require.Empty(t, response.Cookies())
			require.NoError(t, response.Body.Close())

			var sessionCount int
			require.NoError(t, db.Get(&sessionCount, `SELECT count(*) FROM sessions WHERE user_id = $1`, user.ID))
			require.Equal(t, 2, sessionCount, "rejected credentials must not create a session")
		})
	}
}
