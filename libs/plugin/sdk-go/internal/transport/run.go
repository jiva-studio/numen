package transport

import "context"

const (
	// RunContextKey is the key of a tool call's context under which a window names the agent run of the query.
	RunContextKey = "app/run"
	// runHeader names the agent run a host call is made for, so the host records the writes of the call under it.
	runHeader = "Numen-Run"
)

type runKey struct{}

// WithRun returns a context whose host calls name the agent run.
func WithRun(ctx context.Context, run string) context.Context {
	return context.WithValue(ctx, runKey{}, run)
}

func getRun(ctx context.Context) string {
	if run, ok := ctx.Value(runKey{}).(string); ok {
		return run
	}
	return ""
}
