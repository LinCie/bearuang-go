package pagination_test

import (
	"math"
	"net/url"
	"strconv"
	"testing"

	"bearuang/internal/pagination"

	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	for _, tt := range []struct {
		query string
		want  pagination.Params
	}{
		{"", pagination.Params{Limit: 20}},
		{"limit=1", pagination.Params{Limit: 1}},
		{"offset=12", pagination.Params{Limit: 20, Offset: 12}},
		{"limit=100&offset=0", pagination.Params{Limit: 100}},
		{"limit=5&offset=15", pagination.Params{Limit: 5, Offset: 15}},
		{"search=coffee", pagination.Params{Limit: 20, Search: "coffee"}},
		{"search=coffee&limit=5&offset=15", pagination.Params{Limit: 5, Offset: 15, Search: "coffee"}},
		{"offset=" + strconv.Itoa(math.MaxInt), pagination.Params{Limit: 20, Offset: math.MaxInt}},
	} {
		t.Run("valid/"+tt.query, func(t *testing.T) {
			values, err := url.ParseQuery(tt.query)
			require.NoError(t, err)
			got, err := pagination.Parse(values)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}

	for _, query := range []string{
		"limit=0", "limit=-1", "limit=101", "limit=abc", "limit=1.5", "limit=", "limit=9223372036854775808",
		"offset=-1", "offset=abc", "offset=1.5", "offset=", "offset=9223372036854775808",
	} {
		t.Run("invalid/"+query, func(t *testing.T) {
			values, err := url.ParseQuery(query)
			require.NoError(t, err)
			_, err = pagination.Parse(values)
			require.Error(t, err)
		})
	}
}
