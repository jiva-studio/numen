package watchhub

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/rjeczalik/notify"
)

// An event that finds the channel of a follower full is dropped, and the follower hears that it lost one.
func TestAFollowerWithAFullChannelHearsThatItLostAnEvent(t *testing.T) {
	dirs := makeTree(t, "vault")
	system := newFakeSystem(t)
	h := newHub(system)
	c := make(chan notify.EventInfo, 1)
	lost := make(chan struct{}, 1)
	stop, err := h.WatchReportingLoss(dirs["vault"], true, c, lost)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)

	system.emit(filepath.Join(dirs["vault"], "Rivers.md"))
	system.emit(filepath.Join(dirs["vault"], "Deltas.md"))

	select {
	case <-lost:
	case <-time.After(2 * time.Second):
		t.Fatal("the follower did not hear that an event was dropped")
	}
	expectEvent(t, c, filepath.Join(dirs["vault"], "Rivers.md"))
}

// A follower whose channel has room hears of no loss.
func TestAFollowerThatKeepsUpHearsOfNoLoss(t *testing.T) {
	dirs := makeTree(t, "vault")
	system := newFakeSystem(t)
	h := newHub(system)
	c := make(chan notify.EventInfo, 2)
	lost := make(chan struct{}, 1)
	stop, err := h.WatchReportingLoss(dirs["vault"], true, c, lost)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)

	system.emit(filepath.Join(dirs["vault"], "Rivers.md"))
	system.emit(filepath.Join(dirs["vault"], "Deltas.md"))
	expectEvent(t, c, filepath.Join(dirs["vault"], "Rivers.md"))
	expectEvent(t, c, filepath.Join(dirs["vault"], "Deltas.md"))

	select {
	case <-lost:
		t.Error("a follower that kept up heard of a loss")
	default:
	}
}
