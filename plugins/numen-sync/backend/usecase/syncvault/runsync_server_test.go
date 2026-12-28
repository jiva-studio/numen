package syncvault_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
)

const interval = 30 * time.Second

func startRun(t *testing.T, c *synctest.Computer, wakes syncvault.Wakes) {
	t.Helper()
	startRunOver(t, c.RunDeps(interval, wakes))
}

func startRunOver(t *testing.T, deps syncvault.RunDeps) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- syncvault.NewRunSync(deps).Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("RunSync ended with %v, want the error of its context", err)
		}
	})
}

func hasHeadOf(t *testing.T, c *synctest.Computer, text string) func() bool {
	t.Helper()
	return func() bool {
		heads := c.ReadChanges(t, c.GetRemoteID(t, source))
		if len(heads) != 1 {
			return false
		}
		plain, isFound := c.FindBlob(t, c.GetKeyOf(t, source, heads[0].GetRevision()), heads[0].GetRevision())
		return isFound && string(plain) == text
	}
}

func TestRunSync_RunsAPassOverEveryConnectedVaultAtStart(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")

	startRun(t, p.a, p.a.NewWakes())

	stacktest.WaitUntil(t, "the note on the server", hasHeadOf(t, p.a, "milk"))
}

func findItem(c *synctest.Computer, key string) (health.Item, bool) {
	for _, item := range c.Health.List() {
		if item.Key == key {
			return item, true
		}
	}
	return health.Item{}, false
}
