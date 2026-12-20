//go:build darwin && !kqueue && cgo

package watchhub

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/rjeczalik/notify"
)

// numbered is one change the fake system reports as FSEvents does, with the number of the event.
type numbered struct {
	path string
	id   uint64
}

func (e numbered) Event() notify.Event { return notify.Create }
func (e numbered) Path() string        { return e.path }
func (e numbered) Sys() any            { return &notify.FSEvent{Path: e.path, ID: e.id} }

// notify delivers each FSEvents event in a goroutine of its own, so an event that came before a follower joined
// can reach the hub after the later events that joining waited for.
func TestAFollowerReceivesNoEventNumberedBeforeItJoined(t *testing.T) {
	dirs := makeTree(t)
	system := newFakeSystem(t)
	h := newHub(system)
	first, _ := follow(t, h, dirs[""], true)
	probe := filepath.Join(dirs[""], ".probe")
	system.emitInfo(numbered{path: probe, id: 20})
	expectEvent(t, first, probe)
	second, _ := follow(t, h, dirs[""], true)

	aside := filepath.Join(dirs[""], "Aside.md")
	note := filepath.Join(dirs[""], "Note.md")
	system.emitInfo(numbered{path: aside, id: 10})
	system.emitInfo(numbered{path: note, id: 30})

	expectEvent(t, first, aside)
	expectEvent(t, first, note)
	expectEvent(t, second, note)
	expectNoEvent(t, second)
}

// A follower of a folder followed alone moves to the watch of the tree when a folder inside is followed. The watch it
// leaves has read it for the last event by then, and the move changes it only after that watch has stopped.
func TestAFollowerMovesToTheWatchOfTheTreeAfterTheWatchItLeavesHasStopped(t *testing.T) {
	dirs := makeTree(t, "vault")
	system := newFakeSystem(t)
	h := newHub(system)
	settings, _ := follow(t, h, dirs[""], false)
	saved := filepath.Join(dirs[""], "numen.json")
	system.emitInfo(numbered{path: saved, id: 20})
	for len(settings) == 0 {
		runtime.Gosched()
	}

	follow(t, h, dirs["vault"], true)

	expectEvent(t, settings, saved)
	later := filepath.Join(dirs[""], "numen.json.lock")
	system.emitInfo(numbered{path: later, id: 30})
	expectEvent(t, settings, later)
}
