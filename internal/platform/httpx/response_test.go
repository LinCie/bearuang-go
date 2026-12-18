package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bearuang/internal/pagination"
	"bearuang/internal/platform/httpx"

	"github.com/stretchr/testify/require"
)

func TestRespondData(t *testing.T) {
	type itemResponse struct {
		ID string `json:"id"`
	}
	response := httptest.NewRecorder()
	httpx.RespondData(response, http.StatusCreated, itemResponse{ID: "item-1"})

	require.Equal(t, http.StatusCreated, response.Code)
	require.Equal(t, "application/json", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"data":{"id":"item-1"}}`, response.Body.String())
}

func TestRespondDataWithPagination(t *testing.T) {
	response := httptest.NewRecorder()
	metadata := pagination.Metadata{Limit: 10, Offset: 20, Total: 15}
	httpx.RespondDataWithPagination(response, []string{}, metadata)

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "application/json", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"data":[],"pagination":{"limit":10,"offset":20,"total":15}}`, response.Body.String())
}
