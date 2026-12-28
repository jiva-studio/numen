package localchanges

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type scanFakeFiles struct {
	stats     map[string]domain.FileStat
	statErr   map[string]error
	statFn    func(ctx context.Context, path string) (domain.FileStat, error)
	statCalls []string
	queries   []host.FileChangeQuery
	listFn    func(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error)
}

func newScanFakeFiles() *scanFakeFiles {
	return &scanFakeFiles{
		stats:   map[string]domain.FileStat{},
		statErr: map[string]error{},
	}
}

func (f *scanFakeFiles) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	f.statCalls = append(f.statCalls, path)
	if f.statFn != nil {
		return f.statFn(ctx, path)
	}
	if err, isSet := f.statErr[path]; isSet {
		return domain.FileStat{}, err
	}
	if stat, isFound := f.stats[path]; isFound {
		return stat, nil
	}
	return domain.FileStat{}, host.ErrNotExist
}

func (f *scanFakeFiles) Read(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, host.ErrNotExist
}

func (f *scanFakeFiles) Write(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

func (f *scanFakeFiles) Create(_ context.Context, _ string, _ []byte) error { return nil }

func (f *scanFakeFiles) ListFileChanges(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	f.queries = append(f.queries, q)
	if f.listFn != nil {
		return f.listFn(ctx, q)
	}
	return host.FileChangePage{Next: q.Since}, nil
}

type scanFakeStore struct {
	data     map[string][]byte
	readErr  error
	writeErr error
}

func newScanFakeStore() *scanFakeStore {
	return &scanFakeStore{data: map[string][]byte{}}
}

func (s *scanFakeStore) Read(_ context.Context, name string) ([]byte, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	b, isFound := s.data[name]
	if !isFound {
		return nil, host.ErrNotExist
	}
	return slices.Clone(b), nil
}

func (s *scanFakeStore) Write(_ context.Context, name string, content []byte) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	s.data[name] = slices.Clone(content)
	return nil
}

func (s *scanFakeStore) Append(_ context.Context, _ string, _ []byte) error { return nil }
func (s *scanFakeStore) List(_ context.Context) ([]host.StoreFile, error)   { return nil, nil }
func (s *scanFakeStore) Delete(_ context.Context, name string) error {
	delete(s.data, name)
	return nil
}

type scanFakeHost struct {
	files *scanFakeFiles
	store *scanFakeStore
}

func (h *scanFakeHost) GetVaults(_ context.Context) ([]domain.Vault, error) { return nil, nil }
func (h *scanFakeHost) GetFiles(_ domain.VaultID) ports.Files               { return h.files }
func (h *scanFakeHost) GetAbsent(_ domain.VaultID) ports.Absent             { return nil }
func (h *scanFakeHost) GetTransfers(_ domain.VaultID) ports.Transfers       { return nil }
func (h *scanFakeHost) Store(_ domain.VaultID) ports.Store                  { return h.store }

type scanFakeSightings struct {
	snapshots  map[string]note.FileSnapshot
	readErr    error
	writeErr   error
	writeFn    func(call int, data map[string]note.FileSnapshot) error
	writeCount int
}

func newScanFakeSightings() *scanFakeSightings {
	return &scanFakeSightings{snapshots: map[string]note.FileSnapshot{}}
}

func (s *scanFakeSightings) ReadSightings(_ context.Context, _ domain.VaultID) (map[string]note.FileSnapshot, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return maps.Clone(s.snapshots), nil
}

func (s *scanFakeSightings) WriteSightings(_ context.Context, _ domain.VaultID, data map[string]note.FileSnapshot) error {
	s.writeCount++
	if s.writeFn != nil {
		if err := s.writeFn(s.writeCount, data); err != nil {
			return err
		}
	}
	if s.writeErr != nil {
		return s.writeErr
	}
	s.snapshots = maps.Clone(data)
	return nil
}

type scanFixture struct {
	files     *scanFakeFiles
	store     *scanFakeStore
	sightings *scanFakeSightings
	clock     *detectFakeClock
	uc        *ScanLocalChanges
}

func newScanFixture() *scanFixture {
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	sf := &scanFixture{
		files:     newScanFakeFiles(),
		store:     newScanFakeStore(),
		sightings: newScanFakeSightings(),
		clock:     &detectFakeClock{now: now},
	}
	sf.setCursor(host.FileChangeCursor{FeedID: "feed-1", Seq: 1})
	sf.uc = NewScanLocalChanges(Deps{
		Host:  &scanFakeHost{files: sf.files, store: sf.store},
		State: sf.sightings,
		Clock: sf.clock,
	})
	return sf
}

func (sf *scanFixture) setCursor(c host.FileChangeCursor) {
	raw, err := json.Marshal(c)
	if err == nil {
		sf.store.data[cursorFile] = raw
	}
}

func TestScanLocalChangesExecuteErrors(t *testing.T) {
	t.Run("returns ReadSightings error", func(t *testing.T) {
		sf := newScanFixture()
		wantErr := errors.New("read failed")
		sf.sightings.readErr = wantErr

		_, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns follow error from feed", func(t *testing.T) {
		sf := newScanFixture()
		wantErr := errors.New("feed broken")
		sf.files.listFn = func(_ context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
			return host.FileChangePage{}, wantErr
		}

		_, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns WriteSightings error when snapshots change", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["a.md"] = note.FileSnapshot{Hash: "old-hash", Size: 10, SourceID: 1}
		sf.files.stats["a.md"] = domain.FileStat{Hash: "new-hash", Size: 12, ModTime: sf.clock.now.Add(-time.Minute)}
		wantErr := errors.New("write failed")
		sf.sightings.writeErr = wantErr

		_, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns context error during stat", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["a.md"] = note.FileSnapshot{Hash: "h1", Size: 5, SourceID: 1}
		ctx, cancel := context.WithCancel(t.Context())
		sf.files.statFn = func(_ context.Context, _ string) (domain.FileStat, error) {
			cancel()
			return domain.FileStat{}, errors.New("io interrupted")
		}

		_, _, err := sf.uc.Execute(ctx, transfer.ScanInput{VaultID: "v1"})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute() err = %v, want context.Canceled", err)
		}
	})
}

func TestScanLocalChangesExecuteSortingAndSettleBoundary(t *testing.T) {
	sf := newScanFixture()
	settledTime := sf.clock.now.Add(-settleTime)
	unsettledTime := sf.clock.now.Add(-settleTime + time.Second)

	sf.sightings.snapshots["z.md"] = note.FileSnapshot{Hash: "hz", Size: 20, SourceID: 3}
	sf.sightings.snapshots["a.md"] = note.FileSnapshot{Hash: "ha", Size: 10, SourceID: 1}
	sf.sightings.snapshots["fresh.md"] = note.FileSnapshot{Hash: "hf", Size: 15, SourceID: 2}
	sf.sightings.snapshots["same.md"] = note.FileSnapshot{Hash: "hsame", Size: 5, SourceID: 4}

	sf.files.stats["z.md"] = domain.FileStat{Hash: "hz", Size: 20, ModTime: settledTime}
	sf.files.stats["a.md"] = domain.FileStat{Hash: "ha", Size: 10, ModTime: settledTime.Add(-time.Second)}
	sf.files.stats["fresh.md"] = domain.FileStat{Hash: "hf", Size: 15, ModTime: unsettledTime}

	changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{
		VaultID: "v1",
		Bases:   map[string]string{"same.md": "hsame"},
	})
	if err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	if len(changes) != 2 {
		t.Fatalf("len(changes) = %d, want 2 (%+v)", len(changes), changes)
	}
	if changes[0].Path != "a.md" || changes[0].Hash != "ha" || changes[0].Size != 10 || changes[0].ModifiedAt != settledTime.Add(-time.Second).UnixNano() {
		t.Fatalf("changes[0] = %+v", changes[0])
	}
	if changes[1].Path != "z.md" || changes[1].Hash != "hz" || changes[1].Size != 20 || changes[1].ModifiedAt != settledTime.UnixNano() {
		t.Fatalf("changes[1] = %+v", changes[1])
	}
	if slices.Contains(sf.files.statCalls, "same.md") {
		t.Fatalf("same.md should be skipped without StatFile when snapshot hash matches base")
	}
	if sf.sightings.writeCount != 1 {
		t.Fatalf("writeCount = %d, want 1", sf.sightings.writeCount)
	}
}

func TestScanLocalChangesExecuteSkipsWriteWhenUnchanged(t *testing.T) {
	sf := newScanFixture()
	sf.sightings.snapshots["a.md"] = note.FileSnapshot{Hash: "h1", Size: 10, SourceID: 1}

	changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{
		VaultID: "v1",
		Bases:   map[string]string{"a.md": "h1"},
	})
	if err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("len(changes) = %d, want 0", len(changes))
	}
	if sf.sightings.writeCount != 0 {
		t.Fatalf("writeCount = %d, want 0", sf.sightings.writeCount)
	}
}

func TestScanLocalChangesScanFileEdgeCases(t *testing.T) {
	t.Run("empty snapshot hash still calls StatFile", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["empty.md"] = note.FileSnapshot{Hash: "", SourceID: 1}
		sf.files.stats["empty.md"] = domain.FileStat{Hash: "h1", Size: 8, ModTime: sf.clock.now.Add(-time.Minute)}

		changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Bases:   map[string]string{},
		})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(changes) != 1 || changes[0].Path != "empty.md" {
			t.Fatalf("changes = %+v, want [empty.md]", changes)
		}
	})

	t.Run("stat hash matching base returns no change", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["reverted.md"] = note.FileSnapshot{Hash: "stale-hash", SourceID: 1}
		sf.files.stats["reverted.md"] = domain.FileStat{Hash: "base-hash", Size: 8, ModTime: sf.clock.now.Add(-time.Minute)}

		changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Bases:   map[string]string{"reverted.md": "base-hash"},
		})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(changes) != 0 {
			t.Fatalf("changes = %+v, want empty", changes)
		}
		if sf.sightings.snapshots["reverted.md"].Hash != "base-hash" {
			t.Fatalf("snapshot hash = %q, want base-hash", sf.sightings.snapshots["reverted.md"].Hash)
		}
	})

	t.Run("absent file skipped and kept in sightings", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["absent.md"] = note.FileSnapshot{Hash: "h1", SourceID: 1}
		sf.files.statErr["absent.md"] = host.ErrFileAbsent
		mode := transfer.ScanMode{IsSettlingListed: false, IsUnreadableRefused: true}

		changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", ScanMode: mode})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(changes) != 0 {
			t.Fatalf("changes = %+v, want empty", changes)
		}
		if _, isPresent := sf.sightings.snapshots["absent.md"]; !isPresent {
			t.Fatalf("absent.md should remain in sightings")
		}
	})

	t.Run("not exist and not a note deleted from sightings", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["missing.md"] = note.FileSnapshot{Hash: "h1", SourceID: 1}
		sf.sightings.snapshots["notnote.md"] = note.FileSnapshot{Hash: "h2", SourceID: 2}
		sf.files.statErr["missing.md"] = host.ErrNotExist
		sf.files.statErr["notnote.md"] = host.ErrNotANote

		changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(changes) != 0 {
			t.Fatalf("changes = %+v, want empty", changes)
		}
		if len(sf.sightings.snapshots) != 0 {
			t.Fatalf("snapshots = %+v, want empty", sf.sightings.snapshots)
		}
	})

	t.Run("transient unreadable error skipped without failing scan", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["a.md"] = note.FileSnapshot{Hash: "ha", SourceID: 1}
		sf.sightings.snapshots["b.md"] = note.FileSnapshot{Hash: "hb", SourceID: 2}
		sf.files.statErr["a.md"] = errors.New("permission denied")
		sf.files.stats["b.md"] = domain.FileStat{Hash: "hb", Size: 9, ModTime: sf.clock.now.Add(-time.Minute)}

		changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(changes) != 1 || changes[0].Path != "b.md" {
			t.Fatalf("changes = %+v, want [b.md]", changes)
		}
		if _, isPresent := sf.sightings.snapshots["a.md"]; !isPresent {
			t.Fatalf("unreadable a.md should remain in sightings")
		}
	})
}

func TestUpdateSnapshot(t *testing.T) {
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	priorAt := now.Add(-20 * time.Second).UnixNano()
	modTime := now.Add(-5 * time.Second)
	stat := domain.FileStat{Hash: "h1", Size: 42, ModTime: modTime}

	t.Run("preserves timestamp when hash and modTime match and timestamp nonzero", func(t *testing.T) {
		before := note.FileSnapshot{Hash: "h1", Size: 10, ModifiedAt: modTime.UnixNano(), SourceID: 77, SeenAt: priorAt}
		got := updateSnapshot(before, stat, now)
		if got.SeenAt != priorAt || got.SourceID != 77 || got.Size != 42 || got.Hash != "h1" || got.ModifiedAt != modTime.UnixNano() {
			t.Fatalf("got = %+v", got)
		}
	})

	t.Run("resets timestamp when hash differs", func(t *testing.T) {
		before := note.FileSnapshot{Hash: "h0", ModifiedAt: modTime.UnixNano(), SourceID: 77, SeenAt: priorAt}
		got := updateSnapshot(before, stat, now)
		if got.SeenAt != now.UnixNano() {
			t.Fatalf("timestamp = %d, want %d", got.SeenAt, now.UnixNano())
		}
	})

	t.Run("resets timestamp when modTime differs", func(t *testing.T) {
		before := note.FileSnapshot{Hash: "h1", ModifiedAt: modTime.Add(-time.Second).UnixNano(), SourceID: 77, SeenAt: priorAt}
		got := updateSnapshot(before, stat, now)
		if got.SeenAt != now.UnixNano() {
			t.Fatalf("timestamp = %d, want %d", got.SeenAt, now.UnixNano())
		}
	})

	t.Run("sets timestamp when previous timestamp is zero", func(t *testing.T) {
		before := note.FileSnapshot{Hash: "h1", ModifiedAt: modTime.UnixNano(), SourceID: 77, SeenAt: 0}
		got := updateSnapshot(before, stat, now)
		if got.SeenAt != now.UnixNano() {
			t.Fatalf("timestamp = %d, want %d", got.SeenAt, now.UnixNano())
		}
	})
}

func TestApplyChanges(t *testing.T) {
	t.Run("ignores non-syncable paths", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileAdded, Path: ".trash/secret.md", Hash: "h1", SourceID: 1},
			{Event: host.EventFileAdded, Path: "ok.md", Hash: "h2", Size: 11, ModifiedAt: 100, SourceID: 2},
		})
		if len(snapshots) != 1 {
			t.Fatalf("len(snapshots) = %d, want 1", len(snapshots))
		}
		if snapshots["ok.md"].Hash != "h2" || snapshots["ok.md"].Size != 11 || snapshots["ok.md"].ModifiedAt != 100 || snapshots["ok.md"].SourceID != 2 || snapshots["ok.md"].SeenAt != 0 {
			t.Fatalf("ok.md snapshot = %+v", snapshots["ok.md"])
		}
	})

	t.Run("removes path on EventFileRemoved", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"a.md": {Hash: "h1", SourceID: 1},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileRemoved, Path: "a.md", SourceID: 1},
		})
		if len(snapshots) != 0 {
			t.Fatalf("snapshots = %+v, want empty", snapshots)
		}
	})

	t.Run("moves delete old path by SourceID only for EventFileMoved", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"old.md":  {Hash: "h1", SourceID: 10, SeenAt: 999},
			"keep.md": {Hash: "h2", SourceID: 20},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileMoved, Path: "new.md", Hash: "h1", Size: 5, ModifiedAt: 50, SourceID: 10},
			{Event: host.EventFileChanged, Path: "dup.md", Hash: "h2", Size: 6, ModifiedAt: 60, SourceID: 20},
		})
		if _, isOld := snapshots["old.md"]; isOld {
			t.Fatalf("old.md should be deleted after move")
		}
		if snapshots["new.md"].SourceID != 10 || snapshots["new.md"].SeenAt != 0 {
			t.Fatalf("new.md snapshot = %+v", snapshots["new.md"])
		}
		if _, isKeep := snapshots["keep.md"]; !isKeep {
			t.Fatalf("keep.md should not be deleted by EventFileChanged")
		}
		if _, isDup := snapshots["dup.md"]; !isDup {
			t.Fatalf("dup.md should be present")
		}
	})

	t.Run("move to same path updates in place", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"same.md": {Hash: "h1", SourceID: 30, SeenAt: 500},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileMoved, Path: "same.md", Hash: "h2", Size: 7, ModifiedAt: 70, SourceID: 30},
		})
		if snapshots["same.md"].Hash != "h2" || snapshots["same.md"].SeenAt != 0 {
			t.Fatalf("same.md snapshot = %+v", snapshots["same.md"])
		}
	})

	t.Run("moved to unsyncable target drops the sighting of the source", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"Notes/a.md": {Hash: "h1", SourceID: 1},
			"keep.md":    {Hash: "h2", SourceID: 2},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileMoved, Path: "Notes/a.md~", Hash: "h1", SourceID: 1},
		})
		want := map[string]note.FileSnapshot{"keep.md": {Hash: "h2", SourceID: 2}}
		if !maps.Equal(snapshots, want) {
			t.Fatalf("snapshots = %+v, want only keep.md", snapshots)
		}
	})

	t.Run("moved over 1000 bytes drops the sighting", func(t *testing.T) {
		long := strings.Repeat("Long folder name/", 60) + "a.md"
		snapshots := map[string]note.FileSnapshot{
			"Food/a.md": {Hash: "h1", SourceID: 1},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileMoved, Path: long, Hash: "h1", SourceID: 1},
		})
		if len(snapshots) != 0 {
			t.Fatalf("snapshots = %+v, want none", snapshots)
		}
	})

	t.Run("moved with SourceID 0 to unsyncable target drops nothing", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"x.md": {Hash: "h1", SourceID: 0},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileMoved, Path: "y.md~", Hash: "h2", SourceID: 0},
		})
		want := map[string]note.FileSnapshot{"x.md": {Hash: "h1", SourceID: 0}}
		if !maps.Equal(snapshots, want) {
			t.Fatalf("snapshots = %+v, want x.md", snapshots)
		}
	})

	t.Run("unsyncable removed added and changed change nothing", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"a.md": {Hash: "h1", SourceID: 1},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileRemoved, Path: "a.md~", SourceID: 1},
			{Event: host.EventFileAdded, Path: "b.tmp", Hash: "h3", SourceID: 3},
			{Event: host.EventFileChanged, Path: "desktop.ini", Hash: "h4", SourceID: 4},
		})
		want := map[string]note.FileSnapshot{"a.md": {Hash: "h1", SourceID: 1}}
		if !maps.Equal(snapshots, want) {
			t.Fatalf("snapshots = %+v, want a.md", snapshots)
		}
	})

	t.Run("backup-rename save in one batch", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"a.md": {Hash: "h1", SourceID: 1},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileMoved, Path: "a.md~", Hash: "h1", SourceID: 1},
			{Event: host.EventFileAdded, Path: "a.md", Hash: "h2", SourceID: 2},
		})
		want := map[string]note.FileSnapshot{"a.md": {Hash: "h2", SourceID: 2}}
		if !maps.Equal(snapshots, want) {
			t.Fatalf("snapshots = %+v, want the new a.md", snapshots)
		}
	})

	t.Run("stale source after an unsyncable move", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"a.md": {Hash: "h1", SourceID: 1},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileMoved, Path: "a.md~", Hash: "h1", SourceID: 1},
			{Event: host.EventFileAdded, Path: "a.md", Hash: "h2", SourceID: 2},
			{Event: host.EventFileMoved, Path: "b.md", Hash: "h1", SourceID: 1},
		})
		want := map[string]note.FileSnapshot{"a.md": {Hash: "h2", SourceID: 2}, "b.md": {Hash: "h1", SourceID: 1}}
		if !maps.Equal(snapshots, want) {
			t.Fatalf("snapshots = %+v, want the new a.md and b.md", snapshots)
		}
	})

	t.Run("stale source after a removal", func(t *testing.T) {
		snapshots := map[string]note.FileSnapshot{
			"a.md": {Hash: "h1", SourceID: 1},
		}
		applyChanges(snapshots, []host.FileChange{
			{Event: host.EventFileRemoved, Path: "a.md", SourceID: 1},
			{Event: host.EventFileAdded, Path: "a.md", Hash: "h2", SourceID: 2},
			{Event: host.EventFileMoved, Path: "b.md", Hash: "h1", SourceID: 1},
		})
		want := map[string]note.FileSnapshot{"a.md": {Hash: "h2", SourceID: 2}, "b.md": {Hash: "h1", SourceID: 1}}
		if !maps.Equal(snapshots, want) {
			t.Fatalf("snapshots = %+v, want the new a.md and b.md", snapshots)
		}
	})
}

func TestScanLocalChangesFollowAndReview(t *testing.T) {
	t.Run("apply batch writes sightings and lists change", func(t *testing.T) {
		sf := newScanFixture()
		modTime := sf.clock.now.Add(-time.Minute)
		sf.files.stats["added.md"] = domain.FileStat{Hash: "h-new", Size: 14, ModTime: modTime}

		call := 0
		sf.files.listFn = func(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
			call++
			if call == 1 {
				wantEvents := []string{host.EventFileAdded, host.EventFileChanged, host.EventFileMoved, host.EventFileRemoved}
				if !slices.Equal(q.Events, wantEvents) {
					t.Fatalf("events = %v, want %v", q.Events, wantEvents)
				}
				return host.FileChangePage{
					Changes: []host.FileChange{{Event: host.EventFileAdded, Path: "added.md", Hash: "h-new", Size: 14, ModifiedAt: modTime.UnixNano(), SourceID: 5}},
					Next:    host.FileChangeCursor{FeedID: "feed-1", Seq: 2},
					HasMore: false,
				}, nil
			}
			return host.FileChangePage{Next: q.Since}, nil
		}

		changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(changes) != 1 || changes[0].Path != "added.md" {
			t.Fatalf("changes = %+v, want [added.md]", changes)
		}
		if sf.sightings.writeCount < 1 {
			t.Fatalf("expected WriteSightings to be called")
		}
	})

	t.Run("review clears old sightings and paginates added files", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["stale.md"] = note.FileSnapshot{Hash: "old", SourceID: 99}
		modTime := sf.clock.now.Add(-time.Minute)
		sf.files.stats["p1.md"] = domain.FileStat{Hash: "hp1", Size: 1, ModTime: modTime}
		sf.files.stats["p2.md"] = domain.FileStat{Hash: "hp2", Size: 2, ModTime: modTime}

		step := 0
		sf.files.listFn = func(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
			step++
			switch step {
			case 1:
				return host.FileChangePage{IsReset: true, Next: host.FileChangeCursor{FeedID: "feed-2", Seq: 10}}, nil
			case 2:
				if !slices.Equal(q.Events, []string{host.EventFileAdded}) || q.Since != (host.FileChangeCursor{}) {
					t.Fatalf("head query = %+v", q)
				}
				return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "feed-2", Seq: 10}}, nil
			case 3:
				if q.Since != (host.FileChangeCursor{FeedID: "feed-2", Seq: 0}) {
					t.Fatalf("page 1 cursor = %+v", q.Since)
				}
				return host.FileChangePage{
					Changes: []host.FileChange{{Event: host.EventFileAdded, Path: "p1.md", Hash: "hp1", Size: 1, ModifiedAt: modTime.UnixNano(), SourceID: 1}},
					Next:    host.FileChangeCursor{FeedID: "feed-2", Seq: 1},
					HasMore: true,
				}, nil
			case 4:
				if q.Since != (host.FileChangeCursor{FeedID: "feed-2", Seq: 1}) {
					t.Fatalf("page 2 cursor = %+v", q.Since)
				}
				return host.FileChangePage{
					Changes: []host.FileChange{{Event: host.EventFileAdded, Path: "p2.md", Hash: "hp2", Size: 2, ModifiedAt: modTime.UnixNano(), SourceID: 2}},
					Next:    host.FileChangeCursor{FeedID: "feed-2", Seq: 2},
					HasMore: false,
				}, nil
			default:
				return host.FileChangePage{Next: q.Since, HasMore: false}, nil
			}
		}

		changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: map[string]string{"stale.md": "old"}})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if _, isStale := sf.sightings.snapshots["stale.md"]; isStale {
			t.Fatalf("stale.md should be cleared during review")
		}
		if len(changes) != 2 || changes[0].Path != "p1.md" || changes[1].Path != "p2.md" {
			t.Fatalf("changes = %+v, want [p1.md, p2.md]", changes)
		}
	})

	t.Run("a review fails on a reset page", func(t *testing.T) {
		sf := newScanFixture()
		step := 0
		sf.files.listFn = func(_ context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
			step++
			switch step {
			case 1:
				return host.FileChangePage{IsReset: true, Next: host.FileChangeCursor{FeedID: "feed-2", Seq: 1}}, nil
			case 2:
				return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "feed-2", Seq: 1}}, nil
			default:
				return host.FileChangePage{IsReset: true}, nil
			}
		}

		_, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if !errors.Is(err, changes.ErrReset) {
			t.Fatalf("Execute() err = %v, want %v", err, changes.ErrReset)
		}
	})

	t.Run("a review propagates head and page errors", func(t *testing.T) {
		wantErr := errors.New("list failed")
		t.Run("head query error", func(t *testing.T) {
			sf := newScanFixture()
			step := 0
			sf.files.listFn = func(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
				step++
				if step == 1 {
					return host.FileChangePage{IsReset: true, Next: host.FileChangeCursor{FeedID: "f2", Seq: 1}}, nil
				}
				if step == 2 {
					return host.FileChangePage{}, wantErr
				}
				return host.FileChangePage{Next: q.Since}, nil
			}
			_, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
			if !errors.Is(err, wantErr) {
				t.Fatalf("Execute() err = %v, want %v", err, wantErr)
			}
		})

		t.Run("page query error", func(t *testing.T) {
			sf := newScanFixture()
			step := 0
			sf.files.listFn = func(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
				step++
				switch step {
				case 1:
					return host.FileChangePage{IsReset: true, Next: host.FileChangeCursor{FeedID: "f2", Seq: 1}}, nil
				case 2:
					return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "f2", Seq: 1}}, nil
				case 3:
					return host.FileChangePage{}, wantErr
				default:
					return host.FileChangePage{Next: q.Since}, nil
				}
			}
			_, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
			if !errors.Is(err, wantErr) {
				t.Fatalf("Execute() err = %v, want %v", err, wantErr)
			}
		})
	})
}

type settleSpy struct {
	vaults []domain.VaultID
	times  []time.Time
}

func (s *settleSpy) WakeAt(vault domain.VaultID, at time.Time) {
	s.vaults, s.times = append(s.vaults, vault), append(s.times, at)
}

func TestScanLocalChangesAsksForAWakeWhenAChangeItLeftForLaterSettles(t *testing.T) {
	sf := newScanFixture()
	spy := &settleSpy{}
	sf.uc = NewScanLocalChanges(Deps{Host: &scanFakeHost{files: sf.files, store: sf.store}, State: sf.sightings, Clock: sf.clock, Settle: spy})
	written := sf.clock.now.Add(-3 * time.Second)
	sf.sightings.snapshots["Shopping list.md"] = note.FileSnapshot{Hash: "h2", Size: 5, SourceID: 1}
	sf.files.stats["Shopping list.md"] = domain.FileStat{Hash: "h2", Size: 5, ModTime: written}

	changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: map[string]string{"Shopping list.md": "h1"}})

	if err != nil || len(changes) != 0 {
		t.Fatalf("Execute() = %+v, %v, want no change yet", changes, err)
	}
	if len(spy.times) != 1 || spy.vaults[0] != "v1" || !spy.times[0].Equal(written.Add(settleTime)) {
		t.Errorf("wakes = %v at %v, want v1 once at %v", spy.vaults, spy.times, written.Add(settleTime))
	}
	sf.clock.now = written.Add(settleTime)
	if paths := sf.listPaths(t, map[string]string{"Shopping list.md": "h1"}); len(paths) != 1 {
		t.Errorf("paths once the note is ten seconds old = %v, want the note without a new change", paths)
	}
}

func TestScanLocalChangesAsksForAWakeToReadAChangedFileItCouldNotRead(t *testing.T) {
	sf := newScanFixture()
	spy := &settleSpy{}
	sf.uc = NewScanLocalChanges(Deps{Host: &scanFakeHost{files: sf.files, store: sf.store}, State: sf.sightings, Clock: sf.clock, Settle: spy})
	sf.sightings.snapshots["Shopping list.md"] = note.FileSnapshot{Hash: "h2", Size: 5, SourceID: 1}
	sf.files.statErr["Shopping list.md"] = errors.New("the file is locked")

	changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: map[string]string{"Shopping list.md": "h1"}})

	if err != nil || len(changes) != 0 {
		t.Fatalf("Execute() = %+v, %v, want no change while the file cannot be read", changes, err)
	}
	if want := sf.clock.now.Add(unreadableRetry); len(spy.times) != 1 || spy.vaults[0] != "v1" || !spy.times[0].Equal(want) {
		t.Errorf("wakes = %v at %v, want v1 once at %v", spy.vaults, spy.times, want)
	}
}

func TestGetSettledAt_CountsFromTheFirstSightingOfAFileWhoseTimeIsAhead(t *testing.T) {
	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	ahead := note.FileSnapshot{ModifiedAt: now.Add(time.Hour).UnixNano(), SeenAt: now.Add(-2 * time.Second).UnixNano()}

	if got := getSettledAt(ahead, now); !got.Equal(now.Add(8 * time.Second)) {
		t.Errorf("settled at %v, want 8 seconds from now", got.Sub(now))
	}
}

func TestScanLocalChangesExecuteSightings(t *testing.T) {
	t.Run("returns updated sightings when a file changes", func(t *testing.T) {
		sf := newScanFixture()
		modTime := sf.clock.now.Add(-time.Minute)
		sf.sightings.snapshots["a.md"] = note.FileSnapshot{Hash: "old", Size: 3, SourceID: 1}
		sf.files.stats["a.md"] = domain.FileStat{Hash: "new", Size: 5, ModTime: modTime}

		changes, seen, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(changes) != 1 || changes[0].Hash != "new" {
			t.Errorf("changes = %+v, want one change with the new hash", changes)
		}
		got, isPresent := seen["a.md"]
		if !isPresent || got.Hash != "new" || got.Size != 5 || got.ModifiedAt != modTime.UnixNano() {
			t.Errorf("seen[a.md] = %+v (present=%v), want updated snapshot", got, isPresent)
		}
	})

	t.Run("returns existing sightings when nothing changes", func(t *testing.T) {
		sf := newScanFixture()
		want := note.FileSnapshot{Hash: "same", Size: 4, ModifiedAt: sf.clock.now.Add(-time.Minute).UnixNano(), SourceID: 2}
		sf.sightings.snapshots["b.md"] = want

		_, seen, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: map[string]string{"b.md": "same"}})
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if seen["b.md"] != want {
			t.Errorf("seen[b.md] = %+v, want %+v", seen["b.md"], want)
		}
	})

	t.Run("returns nil sightings on WriteSightings error", func(t *testing.T) {
		sf := newScanFixture()
		sf.sightings.snapshots["a.md"] = note.FileSnapshot{Hash: "old", Size: 3, SourceID: 1}
		sf.files.stats["a.md"] = domain.FileStat{Hash: "new", Size: 5, ModTime: sf.clock.now.Add(-time.Minute)}
		sf.sightings.writeErr = errors.New("write failed")

		_, seen, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"})
		if err == nil {
			t.Fatal("Execute() err = nil, want write error")
		}
		if seen != nil {
			t.Errorf("seen = %+v, want nil on write error", seen)
		}
	})
}

func TestScanLocalChangesRefusesANewFileItCannotReadWhenAskedTo(t *testing.T) {
	sf := newScanFixture()
	sf.sightings.snapshots["Shopping list.md"] = note.FileSnapshot{Hash: "h1", Size: 5, SourceID: 1}
	sf.files.statErr["Shopping list.md"] = errors.New("the file is locked")
	mode := transfer.ScanMode{IsSettlingListed: true, IsUnreadableRefused: true}

	_, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: map[string]string{}, Records: nil, ScanMode: mode})

	if !errors.Is(err, transfer.ErrUnreadable) {
		t.Errorf("error = %v, want ErrUnreadable", err)
	}
}

func (sf *scanFixture) addToFeed(path, hash string, modifiedAt time.Time) host.FileChangeCursor {
	end := host.FileChangeCursor{FeedID: "feed-1", Seq: 2}
	added := host.FileChange{Event: host.EventFileAdded, Path: path, Hash: hash, Size: 4, ModifiedAt: modifiedAt.UnixNano(), SourceID: 1}
	sf.files.stats[path] = domain.FileStat{Path: path, Hash: hash, Size: 4, ModTime: modifiedAt}
	sf.files.listFn = func(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
		if q.Since == end {
			return host.FileChangePage{Next: end}, nil
		}
		return host.FileChangePage{Changes: []host.FileChange{added}, Next: end}, nil
	}
	return end
}

func (sf *scanFixture) listPaths(t *testing.T, bases map[string]string) []string {
	t.Helper()
	changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: bases})
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, len(changes))
	for i, change := range changes {
		paths[i] = change.Path
	}
	return paths
}

func TestScanLocalChanges_ListsAChangeAgainUntilItsBaseIsSet(t *testing.T) {
	sf := newScanFixture()
	sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-time.Minute))

	first, again := sf.listPaths(t, nil), sf.listPaths(t, nil)
	settled := sf.listPaths(t, map[string]string{"Shopping list.md": "milk"})

	if len(first) != 1 || len(again) != 1 {
		t.Errorf("scans before the base is set = %v and %v, want the note in both", first, again)
	}
	if len(settled) != 0 {
		t.Errorf("scan after the base is set = %v, want none", settled)
	}
}

func TestScanLocalChanges_ListsANoteYoungerThanTenSecondsWhenTheInputAsksForIt(t *testing.T) {
	sf := newScanFixture()
	sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-3*time.Second))
	mode := transfer.ScanMode{IsSettlingListed: true, IsUnreadableRefused: false}

	changes, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Bases: nil, Records: nil, ScanMode: mode})

	if err != nil || len(changes) != 1 || changes[0].Path != "Shopping list.md" {
		t.Errorf("Execute() = (%+v, %v), want the note written 3 seconds ago", changes, err)
	}
}

func TestScanLocalChanges_KeepsItsPositionInFeedJSON(t *testing.T) {
	sf := newScanFixture()
	end := sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-time.Minute))

	sf.listPaths(t, nil)

	var position host.FileChangeCursor
	if err := json.Unmarshal(sf.store.data["feed.json"], &position); err != nil {
		t.Fatalf("feed.json is not JSON: %v", err)
	}
	if position != end {
		t.Errorf("position in feed.json = %+v, want %+v", position, end)
	}
}

func TestScanLocalChanges_ListsANoteAgainWhenTheSightingsCouldNotBeStored(t *testing.T) {
	sf := newScanFixture()
	sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-time.Minute))
	errFull := errors.New("disk full")
	sf.sightings.writeFn = func(call int, _ map[string]note.FileSnapshot) error {
		if call == 1 {
			return errFull
		}
		return nil
	}
	if _, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"}); !errors.Is(err, errFull) {
		t.Fatalf("Execute() err = %v, want %v", err, errFull)
	}

	if paths := sf.listPaths(t, nil); len(paths) != 1 {
		t.Errorf("paths of the next scan = %v, want the note", paths)
	}
}

func TestScanLocalChanges_ListsANoteAgainWhenTheSightingsOfANewFeedCouldNotBeStored(t *testing.T) {
	sf := newScanFixture()
	end := sf.addToFeed("Shopping list.md", "milk", sf.clock.now.Add(-time.Minute))
	listFeed := sf.files.listFn
	sf.setCursor(host.FileChangeCursor{FeedID: "feed-0", Seq: 9})
	sf.files.listFn = func(ctx context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
		if q.Since.FeedID == "feed-0" {
			return host.FileChangePage{IsReset: true, Next: end}, nil
		}
		return listFeed(ctx, q)
	}
	errFull := errors.New("disk full")
	sf.sightings.writeFn = func(call int, _ map[string]note.FileSnapshot) error {
		if call == 1 {
			return errFull
		}
		return nil
	}
	if _, _, err := sf.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"}); !errors.Is(err, errFull) {
		t.Fatalf("Execute() err = %v, want %v", err, errFull)
	}

	if paths := sf.listPaths(t, nil); len(paths) != 1 {
		t.Errorf("paths of the next scan = %v, want the note", paths)
	}
}
