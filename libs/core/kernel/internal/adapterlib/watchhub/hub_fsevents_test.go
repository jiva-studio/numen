//go:build darwin && !kqueue && cgo

package watchhub

import (
	"path/filepath"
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
