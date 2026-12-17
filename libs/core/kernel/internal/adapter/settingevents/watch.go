package settingevents

import (
	"os"
	"path/filepath"
	"time"

	"github.com/rjeczalik/notify"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/watchhub"
)

// saveDelay is how long the settings file is left alone after its last event of the system before
// it is read. A save is several events: the file is truncated, written and renamed. Each event starts
// the delay again, so a burst of saves is read once, after the last.
const saveDelay = 100 * time.Millisecond

// backlog is how many events of the system wait for the delay.
const backlog = 64

func watchFile(hub *watchhub.Hub, path string, report func(error), changed func()) func() {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		report(err)
		return func() {}
	}
	raw := make(chan notify.EventInfo, backlog)
	stop, err := hub.Watch(dir, false, raw)
	if err != nil {
		report(err)
		return func() {}
	}
	wait := func() <-chan time.Time { return time.After(saveDelay) }
	return runSaves(filepath.Base(path), raw, stop, wait, changed)
}

// runSaves runs joinSaves and returns the function that ends it. That function returns after a change
// being handled has ended, so nothing reads the file after the watch ended: a read that finds the file
// gone writes the defaults into its folder.
func runSaves(
	name string, raw <-chan notify.EventInfo, stopEvents func(), wait func() <-chan time.Time, changed func(),
) func() {
	quit, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		joinSaves(name, raw, quit, wait, changed)
	}()
	return func() {
		stopEvents()
		close(quit)
		<-ended
	}
}

func joinSaves(
	name string, raw <-chan notify.EventInfo, quit <-chan struct{}, wait func() <-chan time.Time, changed func(),
) {
	var due <-chan time.Time
	for {
		select {
		case <-quit:
			return
		case event := <-raw:
			if filepath.Base(event.Path()) == name {
				due = wait()
			}
		case <-due:
			due = nil
			changed()
		}
	}
}

// FileWatcher watches a settings file through the shared watch hub.
type FileWatcher struct{ Hub *watchhub.Hub }

// WatchFile calls changed after the file at path was saved, and returns the function that ends the watch once
// a change being handled has ended. A failure to watch goes to report.
func (w FileWatcher) WatchFile(path string, report func(error), changed func()) func() {
	return watchFile(w.Hub, path, report, changed)
}
