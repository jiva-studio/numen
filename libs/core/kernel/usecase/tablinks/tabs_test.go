package tablinks

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/tablink"
)

func TestSyncPathOfUnlinkedTabSendsNothing(t *testing.T) {
	r, _ := newTestRegistry(t)
	writeTabs(r, "window-a", []tablink.Tab{plex("plex:1", "A")})

	if r.SyncPath("plex:1", "notes/Orbits.md", "") {
		t.Error("a tab in no group was synced")
	}
}

func TestWriteTabsIgnoresAWindowWithNoWatch(t *testing.T) {
	r, _ := newTestRegistry(t)
	watch := r.Watch("window-a")
	watch.Close()

	r.WriteTabs(Window{ID: "window-a"}, []tablink.Tab{plex("plex:1", "A")})
	r.WriteTabs(Window{ID: "window-b"}, []tablink.Tab{plex("plex:2", "B")})

	if tabs := r.GetSnapshot().Tabs; len(tabs) != 0 {
		t.Errorf("tabs are %+v, want none", tabs)
	}
}
