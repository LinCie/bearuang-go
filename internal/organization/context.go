package organization

import "context"

type contextKey struct{}

func WithContext(ctx context.Context, organizationID string) context.Context {
	return context.WithValue(ctx, contextKey{}, organizationID)
}

func FromContext(ctx context.Context) (string, bool) {
	organizationID, ok := ctx.Value(contextKey{}).(string)
	return organizationID, ok && organizationID != ""
}
