package modelcall

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ActiveCall identifies the row and its owner for the lifetime of a provider call.
type ActiveCall struct {
	OwnerID            string
	IsWindow           bool
	Operation          string
	VaultID            domain.VaultID
	ConnectionID       string
	ConnectionRevision int
	Serial             uint64
}

type windowCallKey struct{}

// WithWindowCall records the host route that submitted a model request.
func WithWindowCall(ctx context.Context) context.Context {
	return context.WithValue(ctx, windowCallKey{}, true)
}

// IsWindowCall reports whether the request came from the window endpoint.
func IsWindowCall(ctx context.Context) bool {
	isWindow, _ := ctx.Value(windowCallKey{}).(bool)
	return isWindow
}
