package scan

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/todos/backend/filter"
	"github.com/jiva-studio/numen/plugins/todos/backend/index"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

type errNoteLister struct {
	err error
}

func (l errNoteLister) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	return nil, l.err
}

type errFrontmatter struct {
	err error
}

func (f errFrontmatter) ReadFrontmatter(_ context.Context, _ host.FrontmatterQuery) (host.FrontmatterPage, error) {
	return host.FrontmatterPage{}, f.err
}

type statOverrideReader struct {
	*reader
	mu     sync.Mutex
	statFn func(path string) (domain.FileStat, error, bool)
	readFn func(path string) ([]byte, domain.FileStat, error, bool)
}

func (r *statOverrideReader) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	r.mu.Lock()
	fn := r.statFn
	r.mu.Unlock()
	if fn != nil {
		if stat, err, ok := fn(path); ok {
			return stat, err
		}
	}
	return r.reader.StatFile(ctx, path)
}

func (r *statOverrideReader) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	r.mu.Lock()
	fn := r.readFn
	r.mu.Unlock()
	if fn != nil {
		if raw, stat, err, ok := fn(path); ok {
			return raw, stat, err
		}
	}
	return r.reader.Read(ctx, path)
}

func TestNewIndexStartsAtRevisionZeroAndScanBumpsRevision(t *testing.T) {
	f := newFixture(nil)
	if state := f.index.GetState(); state.Revision != 0 || state.IsReady {
		t.Fatalf("initial state = %+v, want revision 0 and not ready", state)
	}

	f.scan(t)

	if state := f.index.GetState(); state.Revision != 1 || !state.IsReady {
		t.Errorf("after scan state = %+v, want revision 1 and ready", state)
	}
}

func TestScanReadsUpToEightNotesConcurrently(t *testing.T) {
	notes := map[string]string{}
	for n := range maxReads {
		notes[fmt.Sprintf("n%02d.md", n)] = fmt.Sprintf("- [ ] task %d", n)
	}
	f := newFixture(notes)
	f.reader.entered = make(chan string, maxReads)
	f.reader.release = make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- f.index.Scan(t.Context()) }()

	for range maxReads {
		select {
		case <-f.reader.entered:
		case <-time.After(2 * time.Second):
			close(f.reader.release)
			t.Fatalf("expected %d concurrent reads, timed out", maxReads)
		}
	}
	close(f.reader.release)
	if err := <-done; err != nil {
		t.Fatalf("Scan: %v", err)
	}
}

func TestSecondScanRemovesDeletedNotes(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] keep", "b.md": "- [ ] gone"})
	f.scan(t)

	f.vault.Remove("b.md")
	f.scan(t)

	if got, want := texts(f.list()), []string{"a.md: keep"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tasks after second scan = %v, want %v", got, want)
	}
}

func TestScanPropagatesErrorsFromListerReaderAndFrontmatter(t *testing.T) {
	errBoom := errors.New("boom")

	t.Run("lister error", func(t *testing.T) {
		vault := hosttest.New("notes")
		idx := newTasks(vault, errNoteLister{err: errBoom}, vault, todo.ParseNote)
		if err := idx.Scan(t.Context()); !errors.Is(err, errBoom) {
			t.Errorf("Scan error = %v, want %v", err, errBoom)
		}
		if idx.GetState().IsReady {
			t.Error("index should not be ready after lister error")
		}
	})

	t.Run("reader vault error", func(t *testing.T) {
		f := newFixture(map[string]string{"a.md": "- [ ] one"})
		f.vault.Refuse("a.md", host.ErrNoVault)
		if err := f.index.Scan(t.Context()); !errors.Is(err, host.ErrNoVault) {
			t.Errorf("Scan error = %v, want ErrNoVault", err)
		}
		if f.index.GetState().IsReady {
			t.Error("index should not be ready after ErrNoVault")
		}
	})

	t.Run("frontmatter error", func(t *testing.T) {
		vault := hosttest.New("notes")
		vault.WriteFile("a.md", "- [ ] one")
		idx := newTasks(vault, vault, errFrontmatter{err: errBoom}, todo.ParseNote)
		if err := idx.Scan(t.Context()); !errors.Is(err, errBoom) {
			t.Errorf("Scan error = %v, want %v", err, errBoom)
		}
		if idx.GetState().IsReady {
			t.Error("index should not be ready after frontmatter error")
		}
	})
}

func TestRefreshHandlesInitialScanRenamesOnlyAndFullCheckErrors(t *testing.T) {
	t.Run("refresh with no paths before scan performs initial scan", func(t *testing.T) {
		f := newFixture(map[string]string{"a.md": "- [ ] one"})
		if err := f.index.Refresh(t.Context(), nil, nil); err != nil {
			t.Fatalf("Refresh: %v", err)
		}
		if !f.index.GetState().IsReady {
			t.Error("index should be ready after initial Refresh(nil, nil)")
		}
		if got, want := texts(f.list()), []string{"a.md: one"}; !reflect.DeepEqual(got, want) {
			t.Errorf("tasks = %v, want %v", got, want)
		}
	})

	t.Run("refresh with renames only moves known entries and ignores unknown ones", func(t *testing.T) {
		f := newFixture(map[string]string{"old.md": "- [ ] moved"})
		f.scan(t)
		rev := f.index.GetState().Revision

		if err := f.index.Refresh(t.Context(), nil, []index.Rename{{From: "missing.md", To: "phantom.md"}}); err != nil {
			t.Fatalf("Refresh unknown rename: %v", err)
		}
		if got := f.index.GetState().Revision; got != rev {
			t.Errorf("revision after unknown rename = %d, want %d", got, rev)
		}

		renames := []index.Rename{
			{From: "missing.md", To: "phantom.md"},
			{From: "old.md", To: "new.md"},
		}
		if err := f.index.Refresh(t.Context(), nil, renames); err != nil {
			t.Fatalf("Refresh rename: %v", err)
		}
		if got := f.index.GetState().Revision; got <= rev {
			t.Errorf("revision after known rename = %d, want > %d", got, rev)
		}
		if got, want := texts(f.list()), []string{"new.md: moved"}; !reflect.DeepEqual(got, want) {
			t.Errorf("tasks = %v, want %v", got, want)
		}
	})

	t.Run("refresh with explicit paths does not scan unmentioned notes", func(t *testing.T) {
		f := newFixture(map[string]string{"a.md": "- [ ] a1", "b.md": "- [ ] b1"})
		f.scan(t)

		f.vault.WriteFile("b.md", "- [ ] b2")
		f.refresh(t, "a.md")

		if got, want := texts(f.list()), []string{"a.md: a1", "b.md: b1"}; !reflect.DeepEqual(got, want) {
			t.Errorf("tasks = %v, want %v", got, want)
		}
	})

	t.Run("full refresh after only removing a note bumps revision", func(t *testing.T) {
		f := newFixture(map[string]string{"a.md": "- [ ] keep", "b.md": "- [ ] drop"})
		f.scan(t)
		rev := f.index.GetState().Revision

		f.vault.Remove("b.md")
		if err := f.index.Refresh(t.Context(), nil, nil); err != nil {
			t.Fatalf("Refresh: %v", err)
		}
		if got := f.index.GetState().Revision; got <= rev {
			t.Errorf("revision after removal = %d, want > %d", got, rev)
		}
	})

	t.Run("refresh propagates stat, lister, and frontmatter errors", func(t *testing.T) {
		errBoom := errors.New("boom")

		vault := hosttest.New("notes")
		vault.WriteFile("a.md", "- [ ] one")
		override := &statOverrideReader{reader: newReader(vault)}
		idx := newTasks(override, vault, vault, todo.ParseNote)
		if err := idx.Scan(t.Context()); err != nil {
			t.Fatal(err)
		}
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" {
				return domain.FileStat{}, host.ErrNoVault, true
			}
			return domain.FileStat{}, nil, false
		}
		override.mu.Unlock()
		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); !errors.Is(err, host.ErrNoVault) {
			t.Errorf("Refresh(paths) error = %v, want ErrNoVault", err)
		}
		if err := idx.Refresh(t.Context(), nil, nil); !errors.Is(err, host.ErrNoVault) {
			t.Errorf("Refresh(all) stat error = %v, want ErrNoVault", err)
		}

		override.mu.Lock()
		override.statFn = nil
		override.mu.Unlock()
		idx.notes = errNoteLister{err: errBoom}
		if err := idx.Refresh(t.Context(), nil, nil); !errors.Is(err, errBoom) {
			t.Errorf("Refresh(all) lister error = %v, want %v", err, errBoom)
		}
		idx.notes = vault
		idx.tags.front = errFrontmatter{err: errBoom}
		if err := idx.Refresh(t.Context(), nil, nil); !errors.Is(err, errBoom) {
			t.Errorf("Refresh(all) frontmatter error = %v, want %v", err, errBoom)
		}
	})
}

func TestStoreNoteIgnoresExcludedPathsAndBumpsRevisionOnlyOnChange(t *testing.T) {
	f := newFixture(nil)
	if err := f.index.SetIgnoredFolders(t.Context(), []string{"templates"}); err != nil {
		t.Fatal(err)
	}
	rev := f.index.GetState().Revision

	f.index.StoreNote("templates/a.md", []byte("- [ ] ignored"), domain.FileStat{Kind: domain.KindNote})
	if got := f.index.GetState().Revision; got != rev {
		t.Errorf("revision after ignored StoreNote = %d, want %d", got, rev)
	}
	if len(f.list().Tasks) != 0 {
		t.Errorf("tasks = %v, want empty", f.list().Tasks)
	}

	f.index.StoreNote("a.md", []byte("intro\n- [ ] first"), domain.FileStat{Kind: domain.KindNote, Version: 1})
	afterFirst := f.index.GetState().Revision
	if afterFirst <= rev {
		t.Errorf("revision after StoreNote = %d, want > %d", afterFirst, rev)
	}
	if got, want := texts(f.list()), []string{"a.md: first"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tasks = %v, want %v", got, want)
	}

	f.index.StoreNote("a.md", []byte("intro\n- [ ] first"), domain.FileStat{Kind: domain.KindNote, Version: 2})
	if got := f.index.GetState().Revision; got != afterFirst {
		t.Errorf("revision after identical StoreNote = %d, want %d", got, afterFirst)
	}

	f.index.StoreNote("a.md", []byte("other intro\n- [ ] first"), domain.FileStat{Kind: domain.KindNote, Version: 3})
	if got := f.index.GetState().Revision; got != afterFirst {
		t.Errorf("revision after prose-only StoreNote = %d, want %d", got, afterFirst)
	}
}

func TestWatchReturnsSendError(t *testing.T) {
	f := newFixture(map[string]string{"a.md": "- [ ] first"})
	f.scan(t)
	errStop := errors.New("stop")

	err := f.index.Watch(t.Context(), func(_ index.State) error {
		return errStop
	})
	if !errors.Is(err, errStop) {
		t.Errorf("Watch error = %v, want %v", err, errStop)
	}
}

func TestVisitPreservesChangedAndFirstErrorAndContextCancellation(t *testing.T) {
	t.Run("changed remains true when a later check returns false", func(t *testing.T) {
		firstDone := make(chan struct{})
		changed, err := visit(t.Context(), []string{"a.md", "b.md"}, func(_ context.Context, path string) (bool, error) {
			if path == "a.md" {
				defer close(firstDone)
				return true, nil
			}
			<-firstDone
			return false, nil
		})
		if err != nil || !changed {
			t.Errorf("visit = %v, %v, want true, nil", changed, err)
		}
	})

	t.Run("first error is kept when a later check succeeds", func(t *testing.T) {
		errFirst := errors.New("first")
		firstDone := make(chan struct{})
		_, err := visit(t.Context(), []string{"a.md", "b.md"}, func(_ context.Context, path string) (bool, error) {
			if path == "a.md" {
				defer close(firstDone)
				return false, errFirst
			}
			<-firstDone
			return false, nil
		})
		if !errors.Is(err, errFirst) {
			t.Errorf("visit error = %v, want %v", err, errFirst)
		}
	})

	t.Run("already canceled context returns context error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := visit(ctx, []string{"a.md"}, func(_ context.Context, _ string) (bool, error) {
			return false, nil
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("visit canceled error = %v, want context.Canceled", err)
		}
	})

	t.Run("check error takes precedence over context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		errFirst := errors.New("first")
		_, err := visit(ctx, []string{"a.md"}, func(_ context.Context, _ string) (bool, error) {
			cancel()
			return false, errFirst
		})
		if !errors.Is(err, errFirst) {
			t.Errorf("visit error = %v, want %v", err, errFirst)
		}
	})
}

func TestCheckNoteRecordFailureDropAndIsSameEdgeCases(t *testing.T) {
	vault := hosttest.New("notes")
	vault.WriteFile("a.md", "- [ ] one")
	vault.WriteFile("empty.md", "no tasks")
	baseReader := newReader(vault)
	override := &statOverrideReader{reader: baseReader}
	idx := newTasks(override, vault, vault, todo.ParseNote)
	if err := idx.Scan(t.Context()); err != nil {
		t.Fatal(err)
	}

	t.Run("non-note stat drops known note and ignores unknown path", func(t *testing.T) {
		rev := idx.GetState().Revision
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" || path == "unknown.bin" {
				return domain.FileStat{Kind: domain.KindFile}, nil, true
			}
			return domain.FileStat{}, nil, false
		}
		override.mu.Unlock()

		if err := idx.Refresh(t.Context(), []string{"unknown.bin"}, nil); err != nil {
			t.Fatalf("Refresh unknown non-note: %v", err)
		}
		if got := idx.GetState().Revision; got != rev {
			t.Errorf("revision after unknown non-note = %d, want %d", got, rev)
		}

		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("Refresh known non-note: %v", err)
		}
		if got := idx.GetState().Revision; got <= rev {
			t.Errorf("revision after dropping non-note = %d, want > %d", got, rev)
		}
		if len(idx.List(today, filter.Filter{}, 100).Tasks) != 0 {
			t.Error("a.md should have been dropped")
		}

		override.mu.Lock()
		override.statFn = nil
		override.mu.Unlock()
		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("re-index a.md: %v", err)
		}
	})

	t.Run("stat failure marks unreadable once and repeats without bumping revision", func(t *testing.T) {
		rev := idx.GetState().Revision
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" {
				return domain.FileStat{}, errors.New("io error"), true
			}
			return domain.FileStat{}, nil, false
		}
		override.mu.Unlock()

		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("Refresh io error: %v", err)
		}
		afterFirst := idx.GetState().Revision
		if afterFirst <= rev || idx.Summarize(today).UnreadableCount != 1 {
			t.Errorf("after io error: rev=%d (was %d), unreadable=%d", afterFirst, rev, idx.Summarize(today).UnreadableCount)
		}

		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("Refresh repeated io error: %v", err)
		}
		if got := idx.GetState().Revision; got != afterFirst {
			t.Errorf("revision after repeated unreadable = %d, want %d", got, afterFirst)
		}
	})

	t.Run("ErrNotANote drops unreadable note and bumps revision", func(t *testing.T) {
		rev := idx.GetState().Revision
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" {
				return domain.FileStat{}, host.ErrNotANote, true
			}
			return domain.FileStat{}, nil, false
		}
		override.mu.Unlock()

		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatalf("Refresh ErrNotANote: %v", err)
		}
		if got := idx.GetState().Revision; got <= rev || idx.Summarize(today).UnreadableCount != 0 {
			t.Errorf("after ErrNotANote: rev=%d (was %d), unreadable=%d", got, rev, idx.Summarize(today).UnreadableCount)
		}
	})

	t.Run("ErrUnknownVault and canceled context are returned by recordFailure", func(t *testing.T) {
		changed, err := idx.reader.recordFailure(t.Context(), "a.md", host.ErrUnknownVault)
		if changed || !errors.Is(err, host.ErrUnknownVault) {
			t.Errorf("recordFailure(ErrUnknownVault) = %v, %v, want false, ErrUnknownVault", changed, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		errOther := errors.New("other")
		changed, err = idx.reader.recordFailure(ctx, "a.md", errOther)
		if changed || !errors.Is(err, errOther) {
			t.Errorf("recordFailure(canceled) = %v, %v, want false, %v", changed, err, errOther)
		}
	})

	t.Run("FileID change and unknown path with zero stat both trigger a read", func(t *testing.T) {
		override.mu.Lock()
		override.statFn = nil
		override.mu.Unlock()
		if err := idx.Refresh(t.Context(), []string{"a.md"}, nil); err != nil {
			t.Fatal(err)
		}
		readsBefore := baseReader.readsOf("a.md")
		stat, err := vault.StatFile(t.Context(), "a.md")
		if err != nil {
			t.Fatal(err)
		}
		stat.FileID++
		override.mu.Lock()
		override.statFn = func(path string) (domain.FileStat, error, bool) {
			if path == "a.md" {
				return stat, nil, true
			}
			if path == "zero.md" {
				return domain.FileStat{Kind: domain.KindNote}, nil, true
			}
			return domain.FileStat{}, nil, false
		}
		override.readFn = func(path string) ([]byte, domain.FileStat, error, bool) {
			if path == "zero.md" {
				return []byte("- [ ] from zero"), domain.FileStat{Kind: domain.KindNote}, nil, true
			}
			return nil, domain.FileStat{}, nil, false
		}
		override.mu.Unlock()

		if err := idx.Refresh(t.Context(), []string{"a.md", "zero.md"}, nil); err != nil {
			t.Fatal(err)
		}
		if got := baseReader.readsOf("a.md"); got != readsBefore+1 {
			t.Errorf("reads of a.md after FileID change = %d, want %d", got, readsBefore+1)
		}
		if got := texts(idx.List(today, filter.Filter{}, 100)); !slices.Contains(got, "zero.md: from zero") {
			t.Errorf("tasks = %v, want zero.md: from zero", got)
		}
	})

	t.Run("drop on empty known note or unknown note returns false", func(t *testing.T) {
		if idx.reader.drop("empty.md") {
			t.Error("drop(empty.md) = true, want false")
		}
		if idx.reader.drop("never-existed.md") {
			t.Error("drop(never-existed.md) = true, want false")
		}
	})

	t.Run("isSame distinguishes unreadability, length, nil-vs-empty, and task content", func(t *testing.T) {
		taskA := todo.Task{Text: "a", Status: todo.StatusOpen}
		taskB := todo.Task{Text: "b", Status: todo.StatusOpen}
		if isSame(index.Entry{IsUnreadable: true}, index.Entry{IsUnreadable: false}) {
			t.Error("unreadable vs readable should differ")
		}
		if isSame(index.Entry{Tasks: []todo.Task{taskA}}, index.Entry{Tasks: nil}) {
			t.Error("different lengths should differ")
		}
		if !isSame(index.Entry{Tasks: nil}, index.Entry{Tasks: []todo.Task{}}) {
			t.Error("nil and empty task slices should be equal")
		}
		if !isSame(index.Entry{Tasks: []todo.Task{taskA}}, index.Entry{Tasks: []todo.Task{taskA}}) {
			t.Error("identical tasks should be equal")
		}
		if isSame(index.Entry{Tasks: []todo.Task{taskA}}, index.Entry{Tasks: []todo.Task{taskB}}) {
			t.Error("different tasks should differ")
		}
	})
}

// ListFields and Watch are the index's; the queries offer the same names.
func (t *tasks) ListFields() index.Fields { return t.Index.ListFields() }

func (t *tasks) Watch(ctx context.Context, send func(index.State) error) error {
	return t.Revision.Watch(ctx, send)
}
