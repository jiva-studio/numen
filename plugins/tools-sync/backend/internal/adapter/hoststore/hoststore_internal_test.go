package hoststore

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type memStore struct {
	ports.Store
	data      map[string][]byte
	writes    int
	readErr   error
	writeErr  error
	deleteErr error
}

func newMemStore() *memStore {
	return &memStore{data: map[string][]byte{}}
}

func (m *memStore) Read(_ context.Context, name string) ([]byte, error) {
	if m.readErr != nil {
		return nil, m.readErr
	}
	raw, ok := m.data[name]
	if !ok {
		return nil, host.ErrNotExist
	}
	return append([]byte(nil), raw...), nil
}

func (m *memStore) Write(_ context.Context, name string, content []byte) error {
	m.writes++
	if m.writeErr != nil {
		return m.writeErr
	}
	m.data[name] = append([]byte(nil), content...)
	return nil
}

func (m *memStore) Delete(_ context.Context, name string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	delete(m.data, name)
	return nil
}

type memHost struct {
	ports.Host
	store ports.Store
}

func (h memHost) Store(domain.VaultID) ports.Store { return h.store }

func (h memHost) GetAbsent(domain.VaultID) ports.Absent { return noAbsentFiles{} }

type noAbsentFiles struct{ ports.Absent }

func (noAbsentFiles) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) { return nil, nil }

func TestIsLocked_TracksVaultLockState(t *testing.T) {
	t.Parallel()
	state := New(memHost{store: newMemStore()})
	const id domain.VaultID = "v1"

	if NewLinks(state).IsLocked(id) {
		t.Fatal("IsLocked() = true before LockVault")
	}
	unlock, err := NewLinks(state).LockVault(t.Context(), id)
	if err != nil {
		t.Fatalf("LockVault() error = %v", err)
	}
	if !NewLinks(state).IsLocked(id) {
		t.Error("IsLocked() = false while locked")
	}
	unlock()
	if NewLinks(state).IsLocked(id) {
		t.Error("IsLocked() = true after unlock")
	}
}

func TestReadAndWrite_DigestCachingAndErrorPaths(t *testing.T) {
	t.Parallel()
	const id domain.VaultID = "v1"

	t.Run("read populates digest so subsequent identical write is skipped", func(t *testing.T) {
		store := newMemStore()
		link := vaultlink.Link{RemoteVaultID: "aa", ServerSeq: 3}
		raw, err := json.Marshal(toLinkRecord(link))
		if err != nil {
			t.Fatal(err)
		}
		store.data[linkFile] = raw

		state := New(memHost{store: store})
		got, err := NewLinks(state).ReadLink(t.Context(), id)
		if err != nil {
			t.Fatalf("ReadLink() error = %v", err)
		}
		if err := NewLinks(state).WriteLink(t.Context(), id, got); err != nil {
			t.Fatalf("WriteLink() error = %v", err)
		}
		if store.writes != 0 {
			t.Errorf("writes = %d, want 0 after reading identical content", store.writes)
		}
	})

	t.Run("write populates digest without prior read", func(t *testing.T) {
		store := newMemStore()
		state := New(memHost{store: store})
		link := vaultlink.Link{RemoteVaultID: "aa", ServerSeq: 1}
		if err := NewLinks(state).WriteLink(t.Context(), id, link); err != nil {
			t.Fatalf("first WriteLink() error = %v", err)
		}
		if err := NewLinks(state).WriteLink(t.Context(), id, link); err != nil {
			t.Fatalf("second WriteLink() error = %v", err)
		}
		if store.writes != 1 {
			t.Errorf("writes = %d, want 1", store.writes)
		}
	})

	t.Run("read ErrNotExist clears cached digest", func(t *testing.T) {
		store := newMemStore()
		state := New(memHost{store: store})
		link := vaultlink.Link{RemoteVaultID: "aa", ServerSeq: 1}
		if err := NewLinks(state).WriteLink(t.Context(), id, link); err != nil {
			t.Fatal(err)
		}
		delete(store.data, linkFile)
		if _, err := NewLinks(state).ReadLink(t.Context(), id); !errors.Is(err, vaultlink.ErrNotConnected) {
			t.Fatalf("ReadLink() error = %v, want ErrNotConnected", err)
		}
		if err := NewLinks(state).WriteLink(t.Context(), id, link); err != nil {
			t.Fatal(err)
		}
		if store.writes != 2 {
			t.Errorf("writes = %d, want 2 after ErrNotExist cleared digest", store.writes)
		}
	})

	t.Run("failed write clears cached digest", func(t *testing.T) {
		store := newMemStore()
		state := New(memHost{store: store})
		link1 := vaultlink.Link{RemoteVaultID: "aa", ServerSeq: 1}
		link2 := vaultlink.Link{RemoteVaultID: "aa", ServerSeq: 2}
		if err := NewLinks(state).WriteLink(t.Context(), id, link1); err != nil {
			t.Fatal(err)
		}
		errDisk := errors.New("disk full")
		store.writeErr = errDisk
		if err := NewLinks(state).WriteLink(t.Context(), id, link2); !errors.Is(err, errDisk) {
			t.Fatalf("WriteLink(link2) error = %v, want %v", err, errDisk)
		}
		store.writeErr = nil
		if err := NewLinks(state).WriteLink(t.Context(), id, link1); err != nil {
			t.Fatal(err)
		}
		if store.writes != 3 {
			t.Errorf("writes = %d, want 3 after failed write cleared digest", store.writes)
		}
	})

	t.Run("read error and invalid JSON return false and wrapped error", func(t *testing.T) {
		store := newMemStore()
		errRead := errors.New("io error")
		store.readErr = errRead
		state := New(memHost{store: store})

		var out vaultlink.Link
		found, err := state.read(t.Context(), id, linkFile, &out)
		if found || !errors.Is(err, errRead) {
			t.Errorf("read(io error) = (%v, %v), want (false, wrapping %v)", found, err, errRead)
		}

		store.readErr = nil
		store.data[linkFile] = []byte("{bad")
		found, err = state.read(t.Context(), id, linkFile, &out)
		if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); found || !ok || syntaxErr == nil {
			t.Errorf("read(bad json) = (%v, %v), want (false, wrapping *json.SyntaxError)", found, err)
		}
	})

	t.Run("write marshal error wraps json error", func(t *testing.T) {
		state := New(memHost{store: newMemStore()})
		err := state.write(t.Context(), id, "bad.json", func() {})
		if typeErr, ok := errors.AsType[*json.UnsupportedTypeError](err); !ok || typeErr == nil {
			t.Errorf("write(func) error = %v, want wrapped *json.UnsupportedTypeError", err)
		}
	})
}

func TestLinkRecordsStatusSightingsSharesAndForgetErrors(t *testing.T) {
	t.Parallel()
	const id domain.VaultID = "v1"
	errRead := errors.New("read failed")
	errWrite := errors.New("write failed")
	errDelete := errors.New("delete failed")
	errChange := errors.New("change failed")

	store := newMemStore()
	state := New(memHost{store: store})

	// Records roundtrip
	recs := []transfer.FileRecord{{Path: "a.md", BaseHash: "h1"}}
	if err := NewLinks(state).WriteRecords(t.Context(), id, recs); err != nil {
		t.Fatalf("WriteRecords() error = %v", err)
	}
	gotRecs, err := NewLinks(state).ReadRecords(t.Context(), id)
	if err != nil || len(gotRecs) != 1 || gotRecs[0].Path != "a.md" {
		t.Errorf("ReadRecords() = (%+v, %v), want [a.md]", gotRecs, err)
	}

	// Status roundtrip
	ts := time.Date(2026, time.November, 20, 10, 0, 0, 0, time.UTC)
	wantStatus := ports.Status{LastSyncedAt: ts, ConflictCount: 2}
	if err := NewProgress(state).WriteStatus(t.Context(), id, wantStatus); err != nil {
		t.Fatalf("WriteStatus() error = %v", err)
	}
	gotStatus, err := NewProgress(state).ReadStatus(t.Context(), id)
	if err != nil || !gotStatus.LastSyncedAt.Equal(ts) || gotStatus.ConflictCount != 2 {
		t.Errorf("ReadStatus() = (%+v, %v), want %+v", gotStatus, err, wantStatus)
	}

	// Sightings empty and roundtrip
	emptySightings, err := NewProgress(state).ReadSightings(t.Context(), id)
	if err != nil || emptySightings == nil || len(emptySightings) != 0 {
		t.Errorf("ReadSightings(missing) = (%#v, %v), want non-nil empty map", emptySightings, err)
	}
	wantSightings := map[string]note.FileSnapshot{"a.md": {Hash: "h1", Size: 42}}
	if err := NewProgress(state).WriteSightings(t.Context(), id, wantSightings); err != nil {
		t.Fatalf("WriteSightings() error = %v", err)
	}
	gotSightings, err := NewProgress(state).ReadSightings(t.Context(), id)
	if err != nil || gotSightings["a.md"].Hash != "h1" || gotSightings["a.md"].Size != 42 {
		t.Errorf("ReadSightings() = (%+v, %v), want %+v", gotSightings, err, wantSightings)
	}

	// ShareStates roundtrip
	wantShares := []share.Progress{{ShareRootID: "root-1"}}
	if err := NewProgress(state).WriteShareStates(t.Context(), id, wantShares); err != nil {
		t.Fatalf("WriteShareStates() error = %v", err)
	}
	gotShares, err := NewProgress(state).ReadShareStates(t.Context(), id)
	if err != nil || len(gotShares) != 1 || gotShares[0].ShareRootID != "root-1" {
		t.Errorf("ReadShareStates() = (%+v, %v), want %+v", gotShares, err, wantShares)
	}

	// UpdateLink change error
	if err := NewLinks(state).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "aa"}); err != nil {
		t.Fatal(err)
	}
	if err := NewLinks(state).UpdateLink(t.Context(), id, func(*vaultlink.Link) error { return errChange }); !errors.Is(err, errChange) {
		t.Errorf("UpdateLink(change error) = %v, want %v", err, errChange)
	}

	// Read error propagation across all readers
	store.readErr = errRead
	if _, err := NewLinks(state).ReadLink(t.Context(), id); !errors.Is(err, errRead) {
		t.Errorf("ReadLink(err) = %v, want %v", err, errRead)
	}
	if err := NewLinks(state).UpdateLink(t.Context(), id, func(*vaultlink.Link) error { return nil }); !errors.Is(err, errRead) {
		t.Errorf("UpdateLink(read err) = %v, want %v", err, errRead)
	}
	if _, err := NewLinks(state).ReadRecords(t.Context(), id); !errors.Is(err, errRead) {
		t.Errorf("ReadRecords(err) = %v, want %v", err, errRead)
	}
	if _, err := NewProgress(state).ReadStatus(t.Context(), id); !errors.Is(err, errRead) {
		t.Errorf("ReadStatus(err) = %v, want %v", err, errRead)
	}
	if _, err := NewProgress(state).ReadSightings(t.Context(), id); !errors.Is(err, errRead) {
		t.Errorf("ReadSightings(err) = %v, want %v", err, errRead)
	}
	if _, err := NewProgress(state).ReadShareStates(t.Context(), id); !errors.Is(err, errRead) {
		t.Errorf("ReadShareStates(err) = %v, want %v", err, errRead)
	}
	store.readErr = nil

	// Write error propagation across all writers
	store.writeErr = errWrite
	if err := NewLinks(state).WriteRecords(t.Context(), id, []transfer.FileRecord{{Path: "b.md"}}); !errors.Is(err, errWrite) {
		t.Errorf("WriteRecords(err) = %v, want %v", err, errWrite)
	}
	if err := NewProgress(state).WriteStatus(t.Context(), id, ports.Status{ConflictCount: 9}); !errors.Is(err, errWrite) {
		t.Errorf("WriteStatus(err) = %v, want %v", err, errWrite)
	}
	if err := NewProgress(state).WriteSightings(t.Context(), id, map[string]note.FileSnapshot{"b.md": {Hash: "h2"}}); !errors.Is(err, errWrite) {
		t.Errorf("WriteSightings(err) = %v, want %v", err, errWrite)
	}
	if err := NewProgress(state).WriteShareStates(t.Context(), id, []share.Progress{{ShareRootID: "root-2"}}); !errors.Is(err, errWrite) {
		t.Errorf("WriteShareStates(err) = %v, want %v", err, errWrite)
	}
	store.writeErr = nil

	// ForgetVault delete error
	store.deleteErr = errDelete
	if err := NewLinks(state).ForgetVault(t.Context(), id); !errors.Is(err, errDelete) {
		t.Errorf("ForgetVault(err) = %v, want %v", err, errDelete)
	}
}
