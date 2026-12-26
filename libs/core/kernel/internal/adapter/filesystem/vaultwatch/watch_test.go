package vaultwatch_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/watchhub"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/watchhub/watchhubtest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/rjeczalik/notify"
)

func watchVault(t *testing.T, hub *watchhub.Hub, root string) func() []string {
	t.Helper()
	watched, err := vaultwatch.Watcher{Hub: hub}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	return func() []string {
		select {
		case paths := <-changes:
			slices.Sort(paths)
			return paths
		case <-time.After(5 * time.Second):
			t.Fatal("nothing was reported")
			return nil
		}
	}
}

func createFollowedFolder(t *testing.T, root, name string, missing <-chan struct{}) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
		t.Fatal(err)
	}
	// An empty folder asks for the vault to be read again, and changes made before that are not named.
	select {
	case <-missing:
	case <-time.After(5 * time.Second):
		t.Fatalf("the new folder %s was not reported", name)
	}
}

func waitForReports(t *testing.T, changes <-chan []string, want ...string) {
	t.Helper()
	var reported []string
	deadline := time.After(5 * time.Second)
	for len(reported) < len(want) {
		select {
		case paths := <-changes:
			reported = append(reported, paths...)
			slices.Sort(reported)
			reported = slices.Compact(reported)
		case <-deadline:
			t.Fatalf("reported %v, want %v", reported, want)
		}
	}
	if !slices.Equal(reported, want) {
		t.Errorf("reported %v, want %v", reported, want)
	}
}

func watchDeliveries(t *testing.T, hub *watchhub.Hub, root string) func(name string) {
	t.Helper()
	delivered := make(chan notify.EventInfo, 64)
	stop, err := hub.Watch(root, true, delivered)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return func(name string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case event := <-delivered:
				if filepath.Base(event.Path()) == name {
					return
				}
			case <-deadline:
				t.Fatalf("the operating system delivered no change of %s", name)
			}
		}
	}
}

func write(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestOneSaveIsOneReport. Several events arrive for a save, and the same path
// arrives from several of them; what comes out is one batch with one path in
// it, and nothing behind it.
func TestOneSaveIsOneReport(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub(), Options: vaultconfig.Options{DebounceDelay: 200 * time.Millisecond}}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes

	for i := range 5 {
		write(t, root, "Note.md", fmt.Sprintf("# Note\n\nrevision %d\n", i))
	}

	select {
	case paths := <-changes:
		if !slices.Equal(paths, []string{"Note.md"}) {
			t.Fatalf("reported %v", paths)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nothing was reported")
	}

	select {
	case again := <-changes:
		t.Errorf("a second batch followed: %v", again)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestWatchVault_RequestsReloadWhenFolderRemoved(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{
		"Note.md":            "# Note\n",
		"projects/Plan.md":   "# Plan\n",
		"projects/deep/A.md": "# A\n",
	}, nil)
	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	missing := watched.Lost

	// The index holds the contents of the removed folder, so the watcher requests a full vault reload.
	if err := os.Rename(filepath.Join(root, "projects"), filepath.Join(t.TempDir(), "gone")); err != nil {
		t.Fatal(err)
	}

	select {
	case <-missing:
	case paths := <-changes:
		t.Fatalf("reported %v — the notes under a moved folder cannot be named from disk", paths)
	case <-time.After(5 * time.Second):
		t.Fatal("a folder left the vault and nothing was said")
	}
}

// TestAFolderAlreadyThereIsNotItsWholeContents. A folder is reported on its own
// when something inside it changes, and the changed item is reported too. The
// folder is already known, so it adds nothing to what its contents already
// reported.
func TestAFolderAlreadyThereIsNotItsWholeContents(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{
		"Note.md":      "# Note\n",
		"Untouched.md": "# Untouched\n",
		"Aside.md":     "# Aside\n",
	}, nil)
	// A watch opened on a folder created moments earlier reports the files
	// already in it, and these cannot be distinguished from newly arrived
	// files. The watch WaitForWatch places takes them before the one of the vault shares it.
	hub := watchhub.NewHub()
	watchhubtest.WaitForWatch(t, hub, root, true)
	next := watchVault(t, hub, root)

	now := testsupport.GetMachine().Now()
	if err := os.Chtimes(root, now, now); err != nil {
		t.Fatal(err)
	}
	write(t, root, "Note.md", "# Note\n\nedited\n")

	if got := next(); !slices.Equal(got, []string{"Note.md"}) {
		t.Errorf("reported %v, want only the note that changed", got)
	}
}

// TestAFolderWithADotInItsNameIsStillAFolder. A name does not determine whether
// a path is a folder: `2026.archive` is a folder and `Note.md.tmp` is not, and
// only the folder is scanned for notes.
func TestAFolderWithADotInItsNameIsStillAFolder(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{
		"Note.md":              "# Note\n",
		"2026.archive/Kept.md": "# Kept\n",
	}, nil)
	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	missing := watched.Lost

	if err := os.RemoveAll(filepath.Join(root, "2026.archive")); err != nil {
		t.Fatal(err)
	}

	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-missing:
			return
		case paths := <-changes:
			// Removing the folder removes its notes first, and those it can
			// name. The folder itself it cannot.
			for _, path := range paths {
				if path == "2026.archive" {
					t.Fatalf("reported %v — a folder is not a note", paths)
				}
			}
		case <-deadline:
			t.Fatal("a folder left the vault and nothing was said")
		}
	}
}

// TestDebouncingGoesOnWhileNobodyIsListening. The consumer takes as long as a
// reindex to receive events and the operating system does not wait for it. A
// debounce that blocked on the consumer would stop draining the backlog and
// lose later events.
func TestDebouncingContinuesWhileNoListenerIsRegistered(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	hub := watchhub.NewHub()
	watched, err := vaultwatch.Watcher{Hub: hub, Options: vaultconfig.Options{DebounceDelay: 50 * time.Millisecond}}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	awaitDelivery := watchDeliveries(t, hub, root)

	// Two changes, each delivered by the operating system before the next, and nothing reading in between.
	write(t, root, "First.md", "# First\n")
	awaitDelivery("First.md")
	write(t, root, "Second.md", "# Second\n")
	awaitDelivery("Second.md")

	// A batch may report more than changed: a watch opened on a vault reports files that were
	// already present, and these cannot be distinguished from newly arrived files. The operating
	// system says when it says it, so the batches are read until both files are named; a debounce
	// that blocked on the consumer would lose the later one, and nothing would name it.
	named := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for !named["First.md"] || !named["Second.md"] {
		select {
		case paths := <-changes:
			sorted := slices.Clone(paths)
			slices.Sort(sorted)
			if len(slices.Compact(sorted)) != len(paths) {
				t.Fatalf("the batch was %v — a path was named twice", paths)
			}
			for _, path := range paths {
				named[path] = true
			}
		case <-deadline:
			t.Fatalf("only %v were reported", named)
		}
	}
}

func TestAnEditIsReported(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	next := watchVault(t, watchhub.NewHub(), root)

	write(t, root, "Note.md", "# Note\n\nedited\n")

	if got := next(); !slices.Equal(got, []string{"Note.md"}) {
		t.Errorf("reported %v", got)
	}
}

// TestASaveThroughATemporaryFileReportsTheNoteOnce is how editors write: a file beside
// the original, renamed over the top. The hold begins at the write, so a rename after it
// ends comes in a batch of its own.
func TestASaveThroughATemporaryFileReportsTheNoteOnce(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	next := watchVault(t, watchhub.NewHub(), root)

	temp := filepath.Join(root, "Note.md.tmp")
	if err := os.WriteFile(temp, []byte("# Note\n\nedited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temp, filepath.Join(root, "Note.md")); err != nil {
		t.Fatal(err)
	}

	var reported []string
	for !slices.Contains(reported, "Note.md") || !slices.Contains(reported, "Note.md.tmp") {
		reported = append(reported, next()...)
	}
	slices.Sort(reported)
	if !slices.Equal(reported, []string{"Note.md", "Note.md.tmp"}) {
		t.Errorf("reported %v, want the note once and the temporary name that is gone", reported)
	}
}

// TestANewNoteInANewFolderIsReported: the watch is on the tree, and a folder
// made after it started is part of that tree.
func TestANewNoteInANewFolderIsReported(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	missing := watched.Lost

	createFollowedFolder(t, root, "later", missing)
	write(t, root, "later/Added.md", "# Added\n")

	waitForReports(t, changes, "later/Added.md")
}

// TestABookAppearingIsReported. The watcher filters through the same answer the
// walk does, so dropping a book into a folder is the whole gesture.
func TestABookAppearingIsReported(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	if err := os.MkdirAll(filepath.Join(root, "library"), 0o755); err != nil {
		t.Fatal(err)
	}
	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes

	// The folder is part of the watch before the book arrives, and the book is
	// built whole outside the vault and moved in, so it arrives in one event.
	staged := t.TempDir()
	vaulttest.WriteBook(t, staged, "Dropped.epub")
	if err := os.Rename(filepath.Join(staged, "Dropped.epub"), filepath.Join(root, "library", "Dropped.epub")); err != nil {
		t.Fatal(err)
	}

	// Batches are read until the one naming the book, within one deadline.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	for {
		select {
		case paths := <-changes:
			if slices.Contains(paths, "library/Dropped.epub") {
				return
			}
		case <-ctx.Done():
			t.Fatal("a book appeared in the vault and nothing was said")
		}
	}
}

// TestAnImageAppearingIsReported. The watcher reports what the walk reports: every
// regular file the vault does not ignore, whatever its type.
func TestAnImageAppearingIsReported(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	missing := watched.Lost

	createFollowedFolder(t, root, "assets", missing)
	write(t, root, "assets/scan.png", "PNG\n")
	write(t, root, "Note.md", "# Note\n\nedited\n")

	waitForReports(t, changes, "Note.md", "assets/scan.png")
}

// TestWhatTheVaultIgnoresIsNotReported. The rules answer for the watcher and
// the walk alike, so a vault is not indexed differently depending on which one
// found the file.
func TestWhatTheVaultIgnoresIsNotReported(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, []string{"archive/"})
	next := watchVault(t, watchhub.NewHub(), root)

	write(t, root, "archive/Old.md", "# Old\n")
	write(t, root, ".#Note.md", "lock\n")
	write(t, root, "Note.md", "# Note\n\nedited\n")

	if got := next(); !slices.Equal(got, []string{"Note.md"}) {
		t.Errorf("reported %v, want only the note the vault admits to", got)
	}
}

// A file is watched through its folder, so it is still watched after
// replacement: a database written to a temporary file and renamed over the
// original is the same file to its reader.
func TestAFileIsFollowedThroughBeingReplaced(t *testing.T) {
	dir := t.TempDir()
	pos := filepath.Join(dir, "index.db")
	if err := os.WriteFile(pos, []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}

	moved, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchFile(t.Context(), pos)
	if err != nil {
		t.Fatal(err)
	}
	waits := func(why string) {
		t.Helper()
		select {
		case <-moved:
		case <-time.After(5 * time.Second):
			t.Fatal(why)
		}
	}

	// The journal beside it is the same file changing.
	if err := os.WriteFile(pos+"-wal", []byte("written"), 0o644); err != nil {
		t.Fatal(err)
	}
	waits("the journal was written and nothing was reported")

	siblingPath := filepath.Join(dir, "index.db.new")
	if err := os.WriteFile(siblingPath, []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(siblingPath, pos); err != nil {
		t.Fatal(err)
	}
	waits("the file was replaced and nothing was reported")

	// A file with another name in the same folder is not this file. The event
	// left pending by the replacement is consumed first: one message represents
	// everything that happened before it was read.
	for draining := true; draining; {
		select {
		case <-moved:
		case <-time.After(200 * time.Millisecond):
			draining = false
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "other"), []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-moved:
		t.Error("another file in the folder was reported as this one")
	case <-time.After(200 * time.Millisecond):
	}
}

// TestAFolderTheVaultIgnoresGoingAwayIsNotALoss. `git gc`, a fetch and a
// checkout each take a folder inside `.git` away, and an editor takes its own
// scratch folder away on every save. The vault holds nothing under any of them,
// so nothing about it became unknowable.
func TestAFolderTheVaultIgnoresGoingAwayIsNotALoss(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{
		"Note.md":                "# Note\n",
		".git/objects/tmp_abc":   "pack\n",
		"node_modules/left/A.md": "# A\n",
		"archive/deep/Buried.md": "# Buried\n",
	}, []string{"node_modules/", "archive/"})
	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	missing := watched.Lost

	for _, removed := range []string{".git", "node_modules", "archive"} {
		if err := os.RemoveAll(filepath.Join(root, removed)); err != nil {
			t.Fatal(err)
		}
	}
	write(t, root, "Note.md", "# Note\n\nedited\n")

	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-missing:
			t.Fatal("a folder the vault ignores went away and the whole vault was read again")
		case paths := <-changes:
			if !slices.Equal(paths, []string{"Note.md"}) {
				t.Fatalf("reported %v, want only the note the vault admits to", paths)
			}
			return
		case <-deadline:
			t.Fatal("the note was written and nothing was said")
		}
	}
}

// TestAFolderTheVaultIgnoresArrivingIsNotRemembered. A checkout puts a tree
// inside `.git` and the next one takes it away again. The watcher stops at the
// folder the walk stops at, so neither half of that is the vault's.
func TestAFolderTheVaultIgnoresArrivingIsNotRemembered(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	missing := watched.Lost

	// Events arrive in the order they happened, so a batch naming the note is
	// the watcher having already seen the folder arrive.
	write(t, root, ".git/refs/heads/main.md", "# Not a note\n")
	write(t, root, "Note.md", "# Note\n\nedited\n")
	select {
	case <-changes:
	case <-missing:
		t.Fatal("a folder the vault ignores arrived and the whole vault was read again")
	case <-time.After(5 * time.Second):
		t.Fatal("the note was written and nothing was said")
	}

	if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "Note.md", "# Note\n\nedited again\n")

	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-missing:
			t.Fatal("a folder the vault ignores came and went, and the whole vault was read again")
		case paths := <-changes:
			if !slices.Equal(paths, []string{"Note.md"}) {
				t.Fatalf("reported %v, want only the note", paths)
			}
			return
		case <-deadline:
			t.Fatal("the note was written and nothing was said")
		}
	}
}

// TestAVaultReachedThroughALinkIsFollowedLikeAnyOther. The operating system
// names the file it saw change, and what it names is the path with every link
// resolved. A vault in a synced folder is reached through one.
func TestAVaultReachedThroughALinkIsFollowedLikeAnyOther(t *testing.T) {
	physical := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	link := filepath.Join(t.TempDir(), "vault")
	if err := os.Symlink(physical, link); err != nil {
		t.Fatal(err)
	}

	watched, err := vaultwatch.Watcher{Hub: watchhub.NewHub()}.WatchVault(t.Context(), domain.Vault{Path: link})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes
	missing := watched.Lost
	write(t, physical, "Note.md", "# Note\n\nedited\n")

	select {
	case paths := <-changes:
		if !slices.Equal(paths, []string{"Note.md"}) {
			t.Errorf("reported %v, want the note it named", paths)
		}
	case <-missing:
		t.Fatal("the whole vault was read again — the path the system named was taken for one outside it")
	case <-time.After(5 * time.Second):
		t.Fatal("the note was written and nothing was said")
	}
}

// TestAVaultThatIsNeverStillIsStillReported. The hold runs from the first event
// of a batch. A vault written to without pause — a sync client, a checkout —
// never stops long enough for a hold that begins again at every event.
func TestAVaultThatIsNeverStillIsStillReported(t *testing.T) {
	root := vaulttest.CreateVault(t, map[string]string{"Note.md": "# Note\n"}, nil)
	watched, err := vaultwatch.Watcher{
		Hub:     watchhub.NewHub(),
		Options: vaultconfig.Options{DebounceDelay: 200 * time.Millisecond},
	}.WatchVault(t.Context(), domain.Vault{Path: root})
	if err != nil {
		t.Fatal(err)
	}
	changes := watched.Changes

	stop := make(chan struct{})
	writing := make(chan struct{})
	t.Cleanup(func() { close(stop); <-writing })
	go func() {
		defer close(writing)
		for i := range 100 {
			name := filepath.Join(root, fmt.Sprintf("Note%d.md", i))
			if err := os.WriteFile(name, []byte("# Note\n"), 0o644); err != nil {
				return
			}
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	}()

	select {
	case <-changes:
	case <-writing:
		t.Fatal("a vault written to without pause was never reported")
	}
}
