package principal

import (
	"context"

	"bearuang/internal/domain"
)

type contextKey struct{}

func WithContext(ctx context.Context, p domain.Principal) context.Context {
	return context.WithValue(ctx, contextKey{}, p)
}

func FromContext(ctx context.Context) (domain.Principal, bool) {
	p, ok := ctx.Value(contextKey{}).(domain.Principal)
	return p, ok && p.IsValid()
}
