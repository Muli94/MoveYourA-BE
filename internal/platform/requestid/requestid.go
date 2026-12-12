// Package requestid carries the per-request identifier through a context.
package requestid

import (
	"context"
	"crypto/rand"
)

type ctxKey struct{}

// New returns a random identifier, 26 base32 characters.
func New() string {
	return rand.Text()
}

// With returns a context that carries id.
func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// From returns the identifier in ctx, or "" when there is none.
func From(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}
