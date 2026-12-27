package plugins

import (
	"context"
	"testing"
	"time"
)

func waitUntil[T any](t *testing.T, awaited string, check func(ctx context.Context) (last T, isMet bool, err error)) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), startLimit)
	defer cancel()
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	var last T
	for {
		got, isMet, err := check(ctx)
		if err == nil && isMet {
			return got
		}
		if err == nil {
			last = got
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the core did not give %s in %s, the last answer is %+v: %v", awaited, startLimit, last, err)
		case <-poll.C:
		}
	}
}
