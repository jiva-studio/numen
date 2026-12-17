package settingevents

import (
	"os"
	"path/filepath"
	"time"

	"github.com/rjeczalik/notify"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/watchhub"
)

// saveDelay is how long the settings file is left alone after its last event of the system before
// it is read. A save is several events: the file is truncated, written and renamed.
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
	quit := make(chan struct{})
	wait := func() <-chan time.Time { return time.After(saveDelay) }
	go joinSaves(filepath.Base(path), raw, quit, wait, changed)
	return func() {
		stop()
		close(quit)
	}
}

// joinSaves calls changed once the file called name has had no event for as long as wait takes: each
// event of the file starts the wait again, so the saves of a burst are read once, after the last.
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

// WatchFile calls changed after the file at path was saved, and returns the function that ends the watch. A
// failure to watch goes to report.
func (w FileWatcher) WatchFile(path string, report func(error), changed func()) func() {
	return watchFile(w.Hub, path, report, changed)
}
