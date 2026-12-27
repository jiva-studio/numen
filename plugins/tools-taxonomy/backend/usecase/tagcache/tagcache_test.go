package tagcache_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/tags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/internal/adapter/storefile"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/tagcache"
)

// recordedReads is the frontmatter and the feed of a vault, recording each query asked of them. A read
// of frontmatter waits on hold when hold is set, and fails while failing is set.
type recordedReads struct {
	*testsupport.Garden
	mu      sync.Mutex
	asked   []host.FrontmatterQuery
	feeds   int
	hold    chan struct{}
	started chan struct{}
	failing bool
	readErr error
}

func (r *recordedReads) ReadFrontmatter(ctx context.Context, q host.FrontmatterQuery) (host.FrontmatterPage, error) {
	r.mu.Lock()
	r.asked = append(r.asked, q)
	hold, started, failing, readErr := r.hold, r.started, r.failing, r.readErr
	r.mu.Unlock()
	if hold != nil {
		started <- struct{}{}
		<-hold
	}
	if readErr != nil {
		return host.FrontmatterPage{}, readErr
	}
	if failing {
		return host.FrontmatterPage{}, errors.New("the index is busy")
	}
	return r.Garden.ReadFrontmatter(ctx, q)
}

func (r *recordedReads) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	r.mu.Lock()
	r.feeds++
	r.mu.Unlock()
	return r.Garden.ListFileChanges(ctx, q)
}

func (r *recordedReads) take() []host.FrontmatterQuery {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.asked
	r.asked, r.feeds = nil, 0
	return out
}

func (r *recordedReads) getFeedReads() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.feeds
}

// cursorStore is the plugin's store folder of a vault whose writes of the cursor fail while
// isRefused is set.
type cursorStore struct {
	testsupport.Folder
	isRefused    bool
	readErr      error
	writeTagsErr error
	readCount    int
}

func (c *cursorStore) Read(ctx context.Context, name string) ([]byte, error) {
	if name == tagcache.FileName {
		c.readCount++
		if c.readErr != nil {
			return nil, c.readErr
		}
	}
	return c.Folder.Read(ctx, name)
}

func (c *cursorStore) Write(ctx context.Context, name string, content []byte) error {
	if c.isRefused && name == tagcache.CursorFile {
		return errors.New("disk full")
	}
	if c.writeTagsErr != nil && name == tagcache.FileName {
		return c.writeTagsErr
	}
	return c.Folder.Write(ctx, name, content)
}

type scene struct {
	vault *testsupport.Garden
	reads *recordedReads
	store *cursorStore
	cache *tagcache.Caches
}

func newScene(values map[string]any) *scene {
	garden := testsupport.NewGarden(values)
	s := &scene{vault: garden, reads: &recordedReads{Garden: garden}, store: &cursorStore{Folder: testsupport.Folder{}}}
	s.restart()
	return s
}

func (s *scene) restart() {
	s.cache = tagcache.New(func(domain.VaultID) tagcache.Vault {
		return tagcache.Vault{Frontmatter: s.reads, Feed: s.reads, Store: s.store}
	}, storefile.Tags{})
}

func (s *scene) readFile(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := s.store.Folder.Read(t.Context(), tagcache.FileName)
	if err != nil {
		t.Fatal(err)
	}
	var stored struct {
		Version int `json:"version"`
		Notes   map[string]struct {
			Path string   `json:"path"`
			Tags []string `json:"tags"`
		} `json:"notes"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Version != 2 {
		t.Errorf("tags.json is version %d", stored.Version)
	}
	out := map[string][]string{}
	for _, note := range stored.Notes {
		out[note.Path] = note.Tags
	}
	return out
}

func (s *scene) getCounts(t *testing.T) map[string]int {
	t.Helper()
	tree, err := s.cache.GetTree(t.Context(), "garden", "")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	var walk func([]tags.Node)
	walk = func(nodes []tags.Node) {
		for _, node := range nodes {
			out[node.Tag] = node.Count
			walk(node.Children)
		}
	}
	walk(tree)
	return out
}

func (s *scene) update(t *testing.T) {
	t.Helper()
	if err := s.cache.UpdateVault(t.Context(), "garden"); err != nil {
		t.Fatal(err)
	}
}

func TestTheFirstUseReadsEveryNoteAndWritesTheTags(t *testing.T) {
	s := newScene(map[string]any{
		"a.md": []any{"river", "delta"}, "b.md": "river", "c.md": nil,
	})

	counts := s.getCounts(t)

	if counts["river"] != 2 || counts["delta"] != 1 || len(counts) != 2 {
		t.Errorf("counts = %v", counts)
	}
	asked := s.reads.take()
	if len(asked) != 1 || len(asked[0].Paths) != 0 || !slices.Equal(asked[0].Keys, []string{"tags"}) {
		t.Errorf("asked %+v, want one read of the key tags of every note", asked)
	}
	if got := s.readFile(t); !slices.Equal(got["a.md"], []string{"river", "delta"}) || len(got) != 2 {
		t.Errorf("tags.json holds %v", got)
	}
	s.getCounts(t)
	if asked := s.reads.take(); len(asked) != 0 {
		t.Errorf("a second use read %+v again", asked)
	}
}

// pagedReads gives the notes of a vault one page at a time, one note to a page.
type pagedReads struct {
	*testsupport.Garden
}

func (p pagedReads) ReadFrontmatter(ctx context.Context, q host.FrontmatterQuery) (host.FrontmatterPage, error) {
	page, err := p.Garden.ReadFrontmatter(ctx, q)
	at := slices.IndexFunc(page.Notes, func(note host.NoteFrontmatter) bool { return note.Path == q.PageToken })
	at = max(at, 0)
	if at+1 < len(page.Notes) {
		page.NextPageToken = page.Notes[at+1].Path
	}
	page.Notes = page.Notes[at : at+1]
	return page, err
}

func TestEveryPageOfTheNotesIsRead(t *testing.T) {
	garden := testsupport.NewGarden(map[string]any{"a.md": "river", "b.md": "delta", "c.md": "sea"})
	cache := tagcache.New(func(domain.VaultID) tagcache.Vault {
		return tagcache.Vault{Frontmatter: pagedReads{garden}, Feed: garden, Store: testsupport.Folder{}}
	}, storefile.Tags{})

	notes, err := cache.GetMap(t.Context(), "garden")

	if err != nil || len(notes) != 3 {
		t.Errorf("the map is %v, %v, want the tags of three notes", notes, err)
	}
}

func TestAnUpdateReadsTheNoteWhoseFrontmatterChangedAlone(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river", "b.md": "river"})
	s.getCounts(t)
	s.reads.take()

	s.vault.SetTags("a.md", []any{"lake"})
	s.update(t)

	if asked := s.reads.take(); len(asked) != 1 || !slices.Equal(asked[0].Paths, []string{"a.md"}) {
		t.Errorf("asked %+v, want the note alone", asked)
	}
	if counts := s.getCounts(t); counts["river"] != 1 || counts["lake"] != 1 {
		t.Errorf("counts = %v", counts)
	}
	if got := s.readFile(t); !slices.Equal(got["a.md"], []string{"lake"}) {
		t.Errorf("tags.json holds %v", got)
	}
}

func TestARemovedNoteIsDroppedWithoutARead(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river", "b.md": "lake"})
	s.getCounts(t)
	s.reads.take()

	s.vault.Remove("a.md")
	s.update(t)

	if asked := s.reads.take(); len(asked) != 0 {
		t.Errorf("a removal read %+v", asked)
	}
	if counts := s.getCounts(t); len(counts) != 1 || counts["lake"] != 1 {
		t.Errorf("counts = %v", counts)
	}
	if got := s.readFile(t); len(got) != 1 {
		t.Errorf("tags.json holds %v", got)
	}
}

func TestAMovedNoteKeepsItsTagsWithoutARead(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river"})
	s.getCounts(t)
	s.reads.take()

	s.vault.Move("a.md", "rivers/a.md")
	s.update(t)

	if asked := s.reads.take(); len(asked) != 0 {
		t.Errorf("a move read %+v", asked)
	}
	if got := s.readFile(t); len(got) != 1 || !slices.Equal(got["rivers/a.md"], []string{"river"}) {
		t.Errorf("tags.json holds %v, want the tags under the new path", got)
	}
}

func TestAListAskedDuringTheFirstReadWaitsForIt(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river"})
	s.reads.hold, s.reads.started = make(chan struct{}), make(chan struct{}, 2)
	ctx := t.Context()
	first := make(chan error, 1)
	go func() {
		_, err := s.cache.GetTree(ctx, "garden", "")
		first <- err
	}()
	<-s.reads.started
	second := make(chan []tags.Node, 1)
	go func() {
		tree, err := s.cache.GetTree(ctx, "garden", "")
		if err != nil {
			tree = nil
		}
		second <- tree
	}()

	select {
	case <-second:
		t.Fatal("a list was answered while the first read was running")
	case <-time.After(50 * time.Millisecond):
	}
	close(s.reads.hold)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if tree := <-second; len(tree) != 1 || tree[0].Count != 1 {
		t.Errorf("the waiting list got %+v", tree)
	}
}

func TestAFailedUpdateReadsTheSameChangesAtTheNextUse(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river"})
	s.getCounts(t)
	s.vault.SetTags("a.md", "lake")
	s.reads.failing = true
	if err := s.cache.UpdateVault(t.Context(), "garden"); err == nil {
		t.Fatal("a failed read was not reported")
	}
	s.reads.failing = false
	s.reads.take()

	counts := s.getCounts(t)

	if asked := s.reads.take(); len(asked) != 1 || !slices.Equal(asked[0].Paths, []string{"a.md"}) {
		t.Errorf("asked %+v, want the changed note read again", asked)
	}
	if counts["lake"] != 1 || len(counts) != 1 {
		t.Errorf("counts = %v", counts)
	}
}

func TestApplyingABatchTwiceMatchesApplyingItOnce(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river", "b.md": "lake"})
	s.getCounts(t)
	s.vault.SetTags("a.md", "delta")
	s.vault.Remove("b.md")
	s.store.isRefused = true
	if err := s.cache.UpdateVault(t.Context(), "garden"); err == nil {
		t.Fatal("a cursor that was not written was not reported")
	}
	once := s.readFile(t)

	s.store.isRefused = false
	s.restart()
	s.update(t)

	if twice := s.readFile(t); len(twice) != 1 || !slices.Equal(twice["a.md"], once["a.md"]) || len(once) != 1 {
		t.Errorf("tags.json holds %v after the batch once and %v after it twice", once, twice)
	}
}

func TestAnUpdateOfSeveralNotesReadsThemInOneRead(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river", "b.md": "river", "c.md": "river"})
	s.getCounts(t)
	s.reads.take()

	s.vault.SetTags("a.md", "lake")
	s.vault.SetTags("b.md", "delta")
	s.update(t)

	if asked := s.reads.take(); len(asked) != 1 || !slices.Equal(asked[0].Paths, []string{"a.md", "b.md"}) {
		t.Errorf("asked %+v, want one read of both notes", asked)
	}
	if counts := s.getCounts(t); counts["river"] != 1 || counts["lake"] != 1 || counts["delta"] != 1 {
		t.Errorf("counts = %v", counts)
	}
}

func TestARestartReadsOnlyTheChangesMadeWhileThePluginWasNotRunning(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river", "b.md": "river"})
	s.getCounts(t)

	s.vault.SetTags("a.md", "lake")
	s.vault.SetTags("c.md", "delta")
	s.vault.Remove("b.md")
	s.restart()
	s.reads.take()

	if counts := s.getCounts(t); len(counts) != 2 || counts["lake"] != 1 || counts["delta"] != 1 {
		t.Errorf("counts = %v", counts)
	}
	feeds := s.reads.getFeedReads()
	asked := s.reads.take()
	if len(asked) != 1 || !slices.Equal(asked[0].Paths, []string{"a.md", "c.md"}) || feeds != 1 {
		t.Errorf("the restart asked %+v and read the feed %d times, want one read of the changed notes", asked, feeds)
	}
	if got := s.readFile(t); len(got) != 2 || !slices.Equal(got["c.md"], []string{"delta"}) {
		t.Errorf("tags.json holds %v", got)
	}
}

func TestARebuiltIndexReadsEveryNoteAgain(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river"})
	s.getCounts(t)
	s.reads.take()

	s.vault.FeedID = "feed-2"
	s.update(t)

	if asked := s.reads.take(); len(asked) != 1 || len(asked[0].Paths) != 0 {
		t.Errorf("asked %+v, want every note read again", asked)
	}
}

func TestCacheReuseAndReloadOnError(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river"})

	s.getCounts(t)
	if s.store.readCount != 1 {
		t.Fatalf("readCount = %d, want 1", s.store.readCount)
	}
	s.getCounts(t)
	if s.store.readCount != 1 {
		t.Fatalf("second call readCount = %d, want 1", s.store.readCount)
	}

	errBusy := errors.New("index busy")
	s.vault.SetTags("a.md", "lake")
	s.reads.readErr = errBusy
	err := s.cache.UpdateVault(t.Context(), "garden")
	if !errors.Is(err, errBusy) {
		t.Fatalf("UpdateVault err = %v, want %v", err, errBusy)
	}
	s.reads.readErr = nil

	s.getCounts(t)
	if s.store.readCount != 2 {
		t.Fatalf("readCount after failed update = %d, want 2", s.store.readCount)
	}
}

func TestCacheErrorPathsAndCorruptRecovery(t *testing.T) {
	errBusy := errors.New("index busy")
	errStore := errors.New("store read failed")
	errDisk := errors.New("store write failed")

	t.Run("GetMap and GetTree propagate review error", func(t *testing.T) {
		s := newScene(map[string]any{"a.md": "river"})
		s.reads.readErr = errBusy
		if _, err := s.cache.GetMap(t.Context(), "garden"); !errors.Is(err, errBusy) {
			t.Fatalf("GetMap err = %v, want %v", err, errBusy)
		}
		if _, err := s.cache.GetTree(t.Context(), "garden", ""); !errors.Is(err, errBusy) {
			t.Fatalf("GetTree err = %v, want %v", err, errBusy)
		}
	})

	t.Run("store read error", func(t *testing.T) {
		s := newScene(map[string]any{"a.md": "river"})
		s.store.readErr = errStore
		if err := s.cache.UpdateVault(t.Context(), "garden"); !errors.Is(err, errStore) {
			t.Fatalf("UpdateVault err = %v, want %v", err, errStore)
		}
	})

	t.Run("store write error", func(t *testing.T) {
		s := newScene(map[string]any{"a.md": "river"})
		s.store.writeTagsErr = errDisk
		if err := s.cache.UpdateVault(t.Context(), "garden"); !errors.Is(err, errDisk) {
			t.Fatalf("UpdateVault err = %v, want %v", err, errDisk)
		}
	})

	t.Run("corrupt tags file forgets cursor and recovers", func(t *testing.T) {
		s := newScene(map[string]any{"a.md": "river"})
		s.getCounts(t)
		if err := s.store.Folder.Write(t.Context(), tagcache.FileName, []byte("not json")); err != nil {
			t.Fatal(err)
		}
		s.restart()
		s.store.isRefused = true
		if err := s.cache.UpdateVault(t.Context(), "garden"); err == nil {
			t.Fatal("expected error when forgetting cursor fails")
		}
		s.store.isRefused = false
		counts := s.getCounts(t)
		if counts["river"] != 1 {
			t.Fatalf("counts = %v, want river=1 after recovery", counts)
		}
	})
}

func TestANoteMovedWhileItsTagsAreReadKeepsItsTags(t *testing.T) {
	s := newScene(map[string]any{"a.md": "river", "b.md": "river"})
	s.getCounts(t)
	s.vault.SetTags("a.md", []any{"lake"})
	s.reads.hold, s.reads.started = make(chan struct{}), make(chan struct{}, 1)
	updated := make(chan error, 1)
	go func() { updated <- s.cache.UpdateVault(t.Context(), "garden") }()

	<-s.reads.started
	s.vault.Move("a.md", "lakes/a.md")
	close(s.reads.hold)
	if err := <-updated; err != nil {
		t.Fatal(err)
	}
	s.reads.hold = nil
	s.update(t)

	if got := s.readFile(t); len(got["lakes/a.md"]) == 0 {
		t.Errorf("tags.json holds %v, want tags under lakes/a.md: the read by the old path found no note and dropped them", got)
	}
}
