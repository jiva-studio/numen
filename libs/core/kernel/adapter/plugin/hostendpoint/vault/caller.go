package vault

import (
	"context"

	"connectrpc.com/connect"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// changeSetHeader names the change set the writes of a plugin's host call belong to.
const changeSetHeader = "Numen-Change-Set"

func getCallerOption(auth Authority) connect.HandlerOption {
	return connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if pluginID, err := auth.Authenticate(req.Header().Get("Authorization")); err == nil {
				ctx = vaultdomain.WithCaller(ctx, pluginID)
				if auth.IsVaultProvider(pluginID) {
					ctx = vaultdomain.WithVaultProvider(ctx)
				}
				if changeSet := req.Header().Get(changeSetHeader); changeSet != "" {
					ctx = vaultdomain.WithChangeSet(ctx, changeSet)
				}
			}
			return next(ctx, req)
		}
	}))
}
