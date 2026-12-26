package watchhub

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rjeczalik/notify"
)

// created is a folder the fake system reports as made.
type created struct{ path string }

func (e created) Event() notify.Event { return notify.Create }
func (e created) Path() string        { return e.path }
func (e created) Sys() any            { return nil }

// newPerFolderHub returns a hub that places a watch on each folder of a tree, over a system refusing
// the folders named in refusals.
func newPerFolderHub(t *testing.T, refusals map[string]error) (*Hub, *fakeSystem) {
	t.Helper()
	system := newFakeSystem(t)
	system.isNestingAllowed = true
	system.refusals = refusals
	h := newHub(system)
	h.isPerFolder = true
	return h, system
}

func watchTreeOf(t *testing.T, h *Hub, dir string) (c chan notify.EventInfo, unwatched chan error, stop func()) {
	t.Helper()
	c = make(chan notify.EventInfo, 16)
	unwatched = make(chan error, 1)
	stop, err := h.WatchReportingLoss(dir, true, c, nil, unwatched)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return c, unwatched, stop
}

func expectUnwatched(t *testing.T, unwatched <-chan error, words ...string) {
	t.Helper()
	select {
	case err := <-unwatched:
		for _, word := range words {
			if !strings.Contains(err.Error(), word) {
				t.Errorf("the reason %q does not say %q", err, word)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no unwatched folder was reported")
	}
}

func expectAllWatched(t *testing.T, unwatched <-chan error) {
	t.Helper()
	select {
	case err := <-unwatched:
		t.Errorf("reported %v", err)
	case <-time.After(100 * time.Millisecond):
	}
}

func expectWatched(t *testing.T, system *fakeSystem, paths ...string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		watched := system.getWatchedCalls()
		missing := slices.DeleteFunc(slices.Clone(paths), func(path string) bool {
			return slices.Contains(watched, "watch "+path)
		})
		if len(missing) == 0 {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("no watch on %v, placed: %v", missing, watched)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestEachFolderOfAFollowedTreeIsWatched(t *testing.T) {
	dirs := makeTree(t, "vault", "vault/rivers", "vault/rivers/deltas")
	h, system := newPerFolderHub(t, nil)

	_, unwatched, _ := watchTreeOf(t, h, dirs["vault"])

	expectWatched(t, system, dirs["vault"], dirs["vault/rivers"], dirs["vault/rivers/deltas"])
	expectAllWatched(t, unwatched)
}

func TestFoldersPastTheWatchLimitAreReportedAndTheOthersStayWatched(t *testing.T) {
	dirs := makeTree(t, "vault", "vault/lakes", "vault/rivers")
	h, system := newPerFolderHub(t, nil)
	system.refusals = map[string]error{dirs["vault/rivers"]: syscall.ENOSPC}

	c, unwatched, _ := watchTreeOf(t, h, dirs["vault"])

	expectUnwatched(t, unwatched, "fs.inotify.max_user_watches", "sudo sysctl --system")
	expectWatched(t, system, dirs["vault"], dirs["vault/lakes"])
	note := filepath.Join(dirs["vault/lakes"], "Baikal.md")
	system.emit(note)
	expectEvent(t, c, note)
}

func TestAFolderCreatedPastTheWatchLimitIsReportedOnce(t *testing.T) {
	dirs := makeTree(t, "vault")
	rivers, seas := filepath.Join(dirs["vault"], "rivers"), filepath.Join(dirs["vault"], "seas")
	h, system := newPerFolderHub(t, map[string]error{rivers: syscall.ENOSPC, seas: syscall.ENOSPC})
	c, unwatched, _ := watchTreeOf(t, h, dirs["vault"])

	for _, dir := range []string{rivers, seas} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		system.emitInfo(created{dir})
		expectEvent(t, c, dir)
	}

	expectUnwatched(t, unwatched, "fs.inotify.max_user_watches")
	expectAllWatched(t, unwatched)
}

func TestAPlacedFolderPastTheWatchLimitIsReportedAndStillRead(t *testing.T) {
	dirs := makeTree(t, "vault")
	rivers := filepath.Join(dirs["vault"], "rivers")
	h, _ := newPerFolderHub(t, map[string]error{rivers: syscall.ENOSPC})
	_, unwatched, _ := watchTreeOf(t, h, dirs["vault"])
	if err := os.Mkdir(rivers, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := h.Place(rivers); err != nil {
		t.Errorf("Place = %v, want the walk to go on", err)
	}

	expectUnwatched(t, unwatched, "fs.inotify.max_user_watches")
}

func TestNoInotifyInstanceLeftNamesTheInstanceLimit(t *testing.T) {
	dirs := makeTree(t, "vault")
	h, _ := newPerFolderHub(t, map[string]error{dirs["vault"]: syscall.EMFILE})

	_, err := h.Watch(dirs["vault"], true, make(chan notify.EventInfo, 1))

	if err == nil || !strings.Contains(err.Error(), "fs.inotify.max_user_instances") {
		t.Errorf("err = %v, want one naming fs.inotify.max_user_instances", err)
	}
}

func TestAWatchPlacedAfterTheLimitIsRaisedCoversEveryFolder(t *testing.T) {
	dirs := makeTree(t, "vault", "vault/rivers")
	h, system := newPerFolderHub(t, nil)
	system.refusals = map[string]error{dirs["vault/rivers"]: syscall.ENOSPC}
	_, unwatched, stop := watchTreeOf(t, h, dirs["vault"])
	expectUnwatched(t, unwatched)
	stop()

	system.setRefusals(nil)
	_, unwatched, _ = watchTreeOf(t, h, dirs["vault"])

	expectAllWatched(t, unwatched)
	if !slices.Contains(system.getWatchedPaths(), dirs["vault/rivers"]) {
		t.Errorf("watched = %v, want the folder that was past the limit", system.getWatchedPaths())
	}
}

// A vault opened again while the watch of the earlier opening still stands is tried again.
func TestAFollowerJoiningAnIncompleteWatchTriesTheFoldersAgain(t *testing.T) {
	dirs := makeTree(t, "vault", "vault/rivers")
	h, system := newPerFolderHub(t, nil)
	system.refusals = map[string]error{dirs["vault/rivers"]: syscall.ENOSPC}
	_, earlier, _ := watchTreeOf(t, h, dirs["vault"])
	expectUnwatched(t, earlier)

	system.setRefusals(nil)
	_, unwatched, _ := watchTreeOf(t, h, dirs["vault"])

	expectAllWatched(t, unwatched)
	expectWatched(t, system, dirs["vault/rivers"])
}
