package atomicfile

import (
	"context"
	"os"
	"time"
)

func getWaits() []time.Duration {
	return []time.Duration{10 * time.Millisecond, 40 * time.Millisecond, 160 * time.Millisecond}
}

// Rename moves a file over another, waiting out a handle that another process
// holds on it. A backup reader, a search indexer and a virus scanner each open
// a file for short periods, and the file is locked while they do.
// Both names are inside the root, so neither end of the move can be redirected
// outside it by a link.
func Rename(ctx context.Context, root *os.Root, from, to string) error {
	return retryRename(getContextWait(ctx), func() error { return root.Rename(from, to) }, isFileInUse, getWaits())
}

func getContextWait(ctx context.Context) func(time.Duration) error {
	return func(d time.Duration) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}
}

func sleep(d time.Duration) error {
	time.Sleep(d)
	return nil
}

func retryRename(wait func(time.Duration) error, rename func() error, isBusy func(error) bool, waits []time.Duration) error {
	err := rename()
	for _, d := range waits {
		if !isBusy(err) {
			return err
		}
		if err := wait(d); err != nil {
			return err
		}
		err = rename()
	}
	return err
}
