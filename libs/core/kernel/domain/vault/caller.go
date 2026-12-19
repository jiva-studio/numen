package vault

import "context"

type (
	callerKey struct{}
	runKey    struct{}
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

// WithRun returns a context that names the agent run a write is made for.
func WithRun(ctx context.Context, run string) context.Context {
	return context.WithValue(ctx, runKey{}, run)
}

// GetRun returns the run WithRun named, or "" for a write outside a run.
func GetRun(ctx context.Context) string {
	run, ok := ctx.Value(runKey{}).(string)
	if !ok {
		return ""
	}
	return run
}
