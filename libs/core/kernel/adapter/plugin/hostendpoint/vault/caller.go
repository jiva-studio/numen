package vault

import (
	"context"

	"connectrpc.com/connect"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

// runHeader names the agent run a plugin's host call is made for.
const runHeader = "Numen-Run"

func getCallerOption(auth Authority) connect.HandlerOption {
	return connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if pluginID, err := auth.Authenticate(req.Header().Get("Authorization")); err == nil {
				ctx = vaultdomain.WithCaller(ctx, pluginID)
				if auth.IsVaultProvider(pluginID) {
					ctx = vaultdomain.WithVaultProvider(ctx)
				}
				if run := req.Header().Get(runHeader); run != "" {
					ctx = vaultdomain.WithRun(ctx, run)
				}
			}
			return next(ctx, req)
		}
	}))
}
