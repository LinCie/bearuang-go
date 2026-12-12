package testutil

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func MustCreate[T any](t *testing.T, create func(context.Context, T) (T, error), input T) T {
	t.Helper()
	created, err := create(context.Background(), input)
	require.NoError(t, err)
	return created
}
