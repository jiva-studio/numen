package identity

import (
	"context"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/watchstream"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// WatchIdentity reports to the window when the identity of this device may have changed: once when the stream opens and
// again after each change. A keepalive is a message with is_changed unset.
func (h *Handler) WatchIdentity(
	ctx context.Context,
	_ *connect.Request[v1.WatchIdentityRequest],
	out *connect.ServerStream[v1.WatchIdentityResponse],
) error {
	return watchstream.RunWatch(ctx, out, watchstream.ResendInterval, nil, func(ctx context.Context, send func(*v1.WatchIdentityResponse) error) error {
		return h.identity.Identity.Get.Watch(ctx, func() error {
			return send(&v1.WatchIdentityResponse{IsChanged: true})
		})
	})
}
