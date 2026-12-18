package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bearuang/internal/pagination"
	"bearuang/internal/platform/httpx"

	"github.com/stretchr/testify/assert"
)

func TestRespondData(t *testing.T) {
	type itemResponse struct {
		ID string `json:"id"`
	}
	// Given
	response := httptest.NewRecorder()

	// When
	httpx.RespondData(response, http.StatusCreated, itemResponse{ID: "item-1"})

	// Then
	assert.Equal(t, http.StatusCreated, response.Code)
	assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"data":{"id":"item-1"}}`, response.Body.String())
}

func TestRespondDataWithPagination(t *testing.T) {
	// Given
	response := httptest.NewRecorder()
	metadata := pagination.Metadata{Limit: 10, Offset: 20, Total: 15}

	// When
	httpx.RespondDataWithPagination(response, []string{}, metadata)

	// Then
	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"data":[],"pagination":{"limit":10,"offset":20,"total":15}}`, response.Body.String())
}
