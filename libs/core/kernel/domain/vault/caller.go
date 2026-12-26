package vault

import "context"

type (
	callerKey        struct{}
	changeSetKey     struct{}
	revertedKey      struct{}
	vaultProviderKey struct{}
)

// WithCaller returns a context that names the plugin on whose behalf a write is made. A context without a caller is
// the window.
func WithCaller(ctx context.Context, pluginID string) context.Context {
	return context.WithValue(ctx, callerKey{}, pluginID)
}

// GetCaller returns the plugin WithCaller named, or "" for a write of the person.
func GetCaller(ctx context.Context) string {
	pluginID, ok := ctx.Value(callerKey{}).(string)
	if !ok {
		return ""
	}
	return pluginID
}

// WithChangeSet returns a context that names the change set a write belongs to.
func WithChangeSet(ctx context.Context, changeSet string) context.Context {
	return context.WithValue(ctx, changeSetKey{}, changeSet)
}

// GetChangeSet returns the change set WithChangeSet named, or "" for a write on its own.
func GetChangeSet(ctx context.Context) string {
	changeSet, ok := ctx.Value(changeSetKey{}).(string)
	if !ok {
		return ""
	}
	return changeSet
}

// WithRevertedChangeSet returns a context that names the change set a write undoes.
func WithRevertedChangeSet(ctx context.Context, changeSet string) context.Context {
	return context.WithValue(ctx, revertedKey{}, changeSet)
}

// GetRevertedChangeSet returns the change set WithRevertedChangeSet named, or "" for a write that undoes none.
func GetRevertedChangeSet(ctx context.Context) string {
	changeSet, ok := ctx.Value(revertedKey{}).(string)
	if !ok {
		return ""
	}
	return changeSet
}

// WithVaultProvider returns a context that marks the caller as a plugin whose manifest declares the capability
// vault.provider.
func WithVaultProvider(ctx context.Context) context.Context {
	return context.WithValue(ctx, vaultProviderKey{}, true)
}

// IsVaultProvider reports whether WithVaultProvider marked the caller.
func IsVaultProvider(ctx context.Context) bool {
	isProvider, ok := ctx.Value(vaultProviderKey{}).(bool)
	return ok && isProvider
}
