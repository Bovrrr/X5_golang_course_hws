// Package requestid carries the ID of a request through contexts, so the logs of
// all services can be matched.
package requestid

import (
	"context"
	"crypto/rand"
	"encoding/hex"
)

type key struct{}

func New() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func NewContext(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, key{}, id)
}

func From(ctx context.Context) string {
	id, _ := ctx.Value(key{}).(string)
	return id
}
