// Package watchhubtest waits, in tests, for the watches of a hub to be placed.
package watchhubtest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rjeczalik/notify"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/watchhub"
)

// WatchProbe is the name of the file WaitForWatch writes. It is neither a note nor a theme, so no watch reports it.
const WatchProbe = ".numen-watch-probe"

// WaitForWatch returns once the operating system reports changes in dir to the watches of the hub. Some systems place a
// watch after the call that asked for it has returned, and report the files made just before it. The watch WaitForWatch
// places shares the one of the hub that covers dir, and stays until the test ends, so a watch placed on dir later
// shares it too and receives nothing that came before.
func WaitForWatch(tb testing.TB, hub *watchhub.Hub, dir string, isRecursive bool) {
	tb.Helper()
	events := make(chan notify.EventInfo, 64)
	stop, err := hub.Watch(dir, isRecursive, events)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(stop)
	probe := filepath.Join(dir, WatchProbe)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(10 * time.Second)
	for {
		if err := os.WriteFile(probe, nil, 0o600); err != nil {
			tb.Fatal(err)
		}
		select {
		case event := <-events:
			if filepath.Base(event.Path()) == WatchProbe {
				return
			}
		case <-ticker.C:
		case <-deadline:
			tb.Fatalf("the watch of %s reported no change", dir)
		}
	}
}
