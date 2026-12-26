package transport

import "context"

const (
	// RunContextKey is the key of a tool call's context under which a window names the agent run of the query.
	RunContextKey = "app/run"
	// changeSetHeader names the change set of a host call, so the host records the writes of the call under it.
	// The writes of an agent run are in the change set named by the run.
	changeSetHeader = "Numen-Change-Set"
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
