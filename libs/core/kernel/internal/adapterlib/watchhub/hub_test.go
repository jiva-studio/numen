package watchhub

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rjeczalik/notify"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// event is one change the fake system reports.
type event struct{ path string }

func (e event) Event() notify.Event { return notify.Create }
func (e event) Path() string        { return e.path }
func (e event) Sys() any            { return nil }

// fakeSystem places watches in memory and fails a test that places one inside another.
type fakeSystem struct {
	t *testing.T

	mu      sync.Mutex
	watched map[chan<- notify.EventInfo]string
	calls   []string

	refused          string
	isNestingAllowed bool
}

func newFakeSystem(t *testing.T) *fakeSystem {
	t.Helper()
	return &fakeSystem{t: t, watched: make(map[chan<- notify.EventInfo]string)}
}

func getBase(target string) (string, bool) {
	base, isRecursive := strings.CutSuffix(target, string(filepath.Separator)+"...")
	return base, isRecursive
}

func (f *fakeSystem) Watch(target string, c chan<- notify.EventInfo, _ ...notify.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	base, _ := getBase(target)
	if base == f.refused {
		return errors.New("the system refused the watch")
	}
	for _, other := range f.watched {
		otherBase, _ := getBase(other)
		if !f.isNestingAllowed && pathscope.IsWithin(otherBase, base) || pathscope.IsWithin(base, otherBase) {
			f.t.Errorf("%s is placed while %s is watched", target, other)
		}
	}
	f.watched[c] = target
	f.calls = append(f.calls, "watch "+target)
	return nil
}

func (f *fakeSystem) Stop(c chan<- notify.EventInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "stop "+f.watched[c])
	delete(f.watched, c)
}

func (f *fakeSystem) getWatchedPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, target := range f.watched {
		out = append(out, target)
	}
	slices.Sort(out)
	return out
}

func (f *fakeSystem) emit(path string) { f.emitInfo(event{path: path}) }

func (f *fakeSystem) emitInfo(info notify.EventInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := info.Path()
	for c, target := range f.watched {
		base, isRecursive := getBase(target)
		if (isRecursive && pathscope.IsWithin(base, path)) || path == base || filepath.Dir(path) == base {
			c <- info
		}
	}
}

func makeTree(t *testing.T, names ...string) map[string]string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]string{"": root}
	for _, name := range names {
		dirs[name] = filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(dirs[name], 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dirs
}

func follow(t *testing.T, h *Hub, dir string, isRecursive bool) (chan notify.EventInfo, func()) {
	t.Helper()
	c := make(chan notify.EventInfo, 8)
	stop, err := h.Watch(dir, isRecursive, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return c, stop
}

func expectEvent(t *testing.T, c chan notify.EventInfo, path string) {
	t.Helper()
	select {
	case got := <-c:
		if got.Path() != path {
			t.Errorf("heard %s, want %s", got.Path(), path)
		}
	case <-time.After(2 * time.Second):
		t.Errorf("heard nothing of %s", path)
	}
}

func expectNoEvent(t *testing.T, c chan notify.EventInfo) {
	t.Helper()
	select {
	case got := <-c:
		t.Errorf("heard %s", got.Path())
	case <-time.After(50 * time.Millisecond):
	}
}

// A folder followed inside a tree already followed is served from the tree's watch, and letting it
// go leaves the tree watched.
func TestAFolderInsideAFollowedTreeSharesItsWatch(t *testing.T) {
	dirs := makeTree(t, "themes")
	system := newFakeSystem(t)
	h := newHub(system)
	vault, _ := follow(t, h, dirs[""], true)
	themes, stopThemes := follow(t, h, dirs["themes"], false)

	system.emit(filepath.Join(dirs["themes"], "dark.css"))
	expectEvent(t, themes, filepath.Join(dirs["themes"], "dark.css"))
	expectEvent(t, vault, filepath.Join(dirs["themes"], "dark.css"))

	stopThemes()
	if got := system.getWatchedPaths(); !slices.Equal(got, []string{filepath.Join(dirs[""], "...")}) {
		t.Fatalf("watched %v", got)
	}
	system.emit(filepath.Join(dirs[""], "Rivers.md"))
	expectEvent(t, vault, filepath.Join(dirs[""], "Rivers.md"))
	expectNoEvent(t, themes)
}

// A tree followed over a folder already followed takes its watch over: the inner watch stops before
// the tree's is placed, and its follower continues to receive from the tree's.
func TestAWatchOverAnInnerWatchServesItsFollower(t *testing.T) {
	dirs := makeTree(t, "themes")
	system := newFakeSystem(t)
	h := newHub(system)
	themes, stopThemes := follow(t, h, dirs["themes"], false)
	vault, stopVault := follow(t, h, dirs[""], true)

	want := []string{"watch " + dirs["themes"], "stop " + dirs["themes"], "watch " + filepath.Join(dirs[""], "...")}
	if !slices.Equal(system.calls, want) {
		t.Fatalf("the system was asked %v", system.calls)
	}
	system.emit(filepath.Join(dirs["themes"], "dark.css"))
	expectEvent(t, themes, filepath.Join(dirs["themes"], "dark.css"))
	expectEvent(t, vault, filepath.Join(dirs["themes"], "dark.css"))

	stopThemes()
	system.emit(filepath.Join(dirs[""], "Rivers.md"))
	expectEvent(t, vault, filepath.Join(dirs[""], "Rivers.md"))

	stopVault()
	if got := system.getWatchedPaths(); len(got) != 0 {
		t.Errorf("still watched %v", got)
	}
}

// A folder watched inside a folder that is watched alone widens the watch on
// the outer folder to its whole tree, and each watcher receives only the events
// for what it watches.
func TestAFolderInsideAFolderFollowedAloneWidensItsWatch(t *testing.T) {
	dirs := makeTree(t, "settings")
	system := newFakeSystem(t)
	h := newHub(system)
	outer, _ := follow(t, h, dirs[""], false)
	inner, _ := follow(t, h, dirs["settings"], false)

	if got := system.getWatchedPaths(); !slices.Equal(got, []string{filepath.Join(dirs[""], "...")}) {
		t.Fatalf("watched %v", got)
	}
	system.emit(filepath.Join(dirs["settings"], "numen.json"))
	expectEvent(t, inner, filepath.Join(dirs["settings"], "numen.json"))
	expectNoEvent(t, outer)

	system.emit(filepath.Join(dirs[""], "index.db"))
	expectEvent(t, outer, filepath.Join(dirs[""], "index.db"))
	expectNoEvent(t, inner)
}

func TestFoldersApartAreWatchedApart(t *testing.T) {
	dirs := makeTree(t, "one", "two")
	system := newFakeSystem(t)
	h := newHub(system)
	follow(t, h, dirs["one"], true)
	_, stopTwo := follow(t, h, dirs["two"], false)

	want := []string{filepath.Join(dirs["one"], "..."), dirs["two"]}
	if got := system.getWatchedPaths(); !slices.Equal(got, want) {
		t.Fatalf("watched %v", got)
	}
	stopTwo()
	stopTwo()
	if got := system.getWatchedPaths(); !slices.Equal(got, want[:1]) {
		t.Errorf("watched %v", got)
	}
}

// TestAFileAfterPlaceIsReported. The OS reports what happens in a folder once Place returns, and the
// watch on the tree it lies in goes on reporting.
func TestAFileAfterPlaceIsReported(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := NewHub()
	c, stop := follow(t, h, root, true)

	for i := range 30 {
		dir := filepath.Join(root, "folder"+strconv.Itoa(i))
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := h.Place(dir); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "Note.md")
		if err := os.WriteFile(file, []byte("# Note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		waitForPath(t, c, file)
	}

	after := filepath.Join(root, "Root.md")
	if err := os.WriteFile(after, []byte("# Root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForPath(t, c, after)

	stop()
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.placed) != 0 {
		t.Errorf("%d watches stay placed after the last follower went", len(h.placed))
	}
}

func waitForPath(t *testing.T, c chan notify.EventInfo, path string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case got := <-c:
			if got.Path() == path {
				return
			}
		case <-deadline:
			t.Fatalf("heard nothing of %s", path)
		}
	}
}

// A watch put back after a failed placement keeps the channel of the folders placed inside it, and a
// folder placed after that is still drained.
func TestAWatchRestoredAfterAFailedPlacementDrainsItsInnerFolders(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Place watches a folder of its own on Linux alone")
	}
	dirs := makeTree(t, "vault", "vault/first", "vault/second")
	system := newFakeSystem(t)
	system.isNestingAllowed = true
	h := newHub(system)
	follow(t, h, dirs["vault"], true)
	if err := h.Place(dirs["vault/first"]); err != nil {
		t.Fatal(err)
	}

	system.refused = dirs[""]
	if _, err := h.Watch(dirs[""], true, make(chan notify.EventInfo, 8)); err == nil {
		t.Fatal("the refused watch was placed")
	}
	if err := h.Place(dirs["vault/second"]); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		system.emit(filepath.Join(dirs["vault/second"], "Note"+strconv.Itoa(i)+".md"))
	}

	inner := getInnerChannel(t, h)
	timeout := time.After(2 * time.Second)
	for isWaiting := true; isWaiting && len(inner) > 0; {
		select {
		case <-timeout:
			isWaiting = false
		case <-time.After(10 * time.Millisecond):
		}
	}
	if n := len(inner); n > 0 {
		t.Errorf("%d events wait in the channel of the inner folders, and nothing drains it", n)
	}
}

func getInnerChannel(t *testing.T, h *Hub) chan notify.EventInfo {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.placed {
		if p.inner != nil {
			return p.inner
		}
	}
	t.Fatal("no watch holds a channel for inner folders")
	return nil
}
