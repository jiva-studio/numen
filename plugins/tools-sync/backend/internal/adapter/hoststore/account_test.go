package hoststore_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func newState(vaults ...*hosttest.Vault) *hoststore.State {
	for _, other := range vaults[1:] {
		vaults[0].LinkBeside(other)
	}
	return hoststore.New(synctest.Host{Root: vaults[0]})
}

func TestAVaultWithNoJournalFileHasAnEmptyJournal(t *testing.T) {
	state := newState(hosttest.CreateOnDisk(t, "first", nil))

	journal, err := hoststore.NewAccount(state).ReadJournal(t.Context(), restore.KindCatalog)

	if err != nil || len(journal.Entries) != 0 || journal.Kind != restore.KindCatalog {
		t.Fatalf("got %+v, %v", journal, err)
	}
}

func TestWriteJournal_SkipsMissingFolders(t *testing.T) {
	first := hosttest.CreateOnDisk(t, "first", nil)
	gone := hosttest.CreateOnDisk(t, "gone", nil)
	if err := os.RemoveAll(gone.Vault().Path); err != nil {
		t.Fatal(err)
	}
	state := newState(first, gone)
	want := restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{[]byte("a")}}

	if err := hoststore.NewAccount(state).WriteJournal(t.Context(), want); err != nil {
		t.Fatalf("a vault whose folder is gone failed the write: %v", err)
	}

	got, err := hoststore.NewAccount(state).ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil || len(got.Entries) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestWritePin_SkipsMissingFolders(t *testing.T) {
	first := hosttest.CreateOnDisk(t, "first", nil)
	gone := hosttest.CreateOnDisk(t, "gone", nil)
	if err := os.RemoveAll(gone.Vault().Path); err != nil {
		t.Fatal(err)
	}
	state := newState(first, gone)

	if err := hoststore.NewAccount(state).WritePin(t.Context(), "sync.example", []byte("key")); err != nil {
		t.Fatalf("a vault whose folder is gone failed the write: %v", err)
	}

	got, err := hoststore.NewAccount(state).ReadPin(t.Context(), "sync.example")
	if err != nil || string(got) != "key" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestWriteJournal_FailsWhenNoFolderExists(t *testing.T) {
	only := hosttest.CreateOnDisk(t, "only", nil)
	if err := os.RemoveAll(only.Vault().Path); err != nil {
		t.Fatal(err)
	}

	err := hoststore.NewAccount(newState(only)).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: nil})

	if err == nil {
		t.Fatal("a journal kept nowhere must be an error")
	}
}

func TestWritePin_ConcurrentWrites(t *testing.T) {
	state := newState(hosttest.CreateOnDisk(t, "first", nil))
	const count = 32
	var group sync.WaitGroup
	errs := make(chan error, count)
	for i := range count {
		group.Go(func() {
			errs <- hoststore.NewAccount(state).WritePin(t.Context(), fmt.Sprintf("sync-%d.example", i), []byte{byte((i + 1) & 0xff)})
		})
	}
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	for i := range count {
		if key, err := hoststore.NewAccount(state).ReadPin(t.Context(), fmt.Sprintf("sync-%d.example", i)); err != nil || !bytes.Equal(key, []byte{byte((i + 1) & 0xff)}) {
			t.Errorf("pin %d = %v (%v), want it kept", i, key, err)
		}
	}
}

func TestReadEntrySightings_AreNilBeforeAnyWrite(t *testing.T) {
	state := newState(hosttest.CreateOnDisk(t, "first", nil))

	got, err := hoststore.NewAccount(state).ReadEntrySightings(t.Context())

	if err != nil || got != nil {
		t.Fatalf("got %v, %v, want nil and no error", got, err)
	}
}

func TestReadEntrySightings_ReturnsWhatWriteEntrySightingsStored(t *testing.T) {
	state := newState(hosttest.CreateOnDisk(t, "first", nil), hosttest.CreateOnDisk(t, "second", nil))
	want := map[string]int64{"a": 200, "b": 50}
	if err := hoststore.NewAccount(state).WriteEntrySightings(t.Context(), want); err != nil {
		t.Fatal(err)
	}

	got, err := hoststore.NewAccount(state).ReadEntrySightings(t.Context())

	if err != nil || len(got) != 2 || got["a"] != 200 || got["b"] != 50 {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
}

type failingHost struct {
	ports.Host
	emptyVaults bool
	vaultsErr   error
	readErr     error
	writeErr    error
}

func (h failingHost) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	if h.vaultsErr != nil {
		return nil, h.vaultsErr
	}
	if h.emptyVaults {
		return nil, nil
	}
	return h.Host.GetVaults(ctx)
}

func (h failingHost) Store(id domain.VaultID) ports.Store {
	return failingStore{Store: h.Host.Store(id), readErr: h.readErr, writeErr: h.writeErr}
}

type failingStore struct {
	ports.Store
	readErr  error
	writeErr error
}

func (s failingStore) Read(ctx context.Context, name string) ([]byte, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return s.Store.Read(ctx, name)
}

func (s failingStore) Write(ctx context.Context, name string, content []byte) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	return s.Store.Write(ctx, name, content)
}

func TestAccountOperations_PropagateVaultListErrors(t *testing.T) {
	boom := errors.New("list vaults failed")
	state := hoststore.New(failingHost{vaultsErr: boom})

	if _, err := hoststore.NewAccount(state).ReadPin(t.Context(), "sync.example"); !errors.Is(err, boom) {
		t.Errorf("ReadPin err = %v, want %v", err, boom)
	}
	if err := hoststore.NewAccount(state).WritePin(t.Context(), "sync.example", []byte("k")); !errors.Is(err, boom) {
		t.Errorf("WritePin err = %v, want %v", err, boom)
	}
	if _, err := hoststore.NewAccount(state).ReadJournal(t.Context(), restore.KindCatalog); !errors.Is(err, boom) {
		t.Errorf("ReadJournal err = %v, want %v", err, boom)
	}
	if err := hoststore.NewAccount(state).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog}); !errors.Is(err, boom) {
		t.Errorf("WriteJournal err = %v, want %v", err, boom)
	}
	if _, err := hoststore.NewAccount(state).ReadEntrySightings(t.Context()); !errors.Is(err, boom) {
		t.Errorf("ReadEntrySightings err = %v, want %v", err, boom)
	}
	if err := hoststore.NewAccount(state).WriteEntrySightings(t.Context(), map[string]int64{"a": 1}); !errors.Is(err, boom) {
		t.Errorf("WriteEntrySightings err = %v, want %v", err, boom)
	}
}

func TestAccountOperations_PropagateStoreReadAndWriteErrors(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, "first", nil)
	readBoom := errors.New("read failed")
	writeBoom := errors.New("write failed")

	readState := hoststore.New(failingHost{Host: synctest.Host{Root: vault}, readErr: readBoom})
	if _, err := hoststore.NewAccount(readState).ReadPin(t.Context(), "sync.example"); !errors.Is(err, readBoom) {
		t.Errorf("ReadPin err = %v, want %v", err, readBoom)
	}
	if err := hoststore.NewAccount(readState).WritePin(t.Context(), "sync.example", []byte("k")); !errors.Is(err, readBoom) {
		t.Errorf("WritePin read err = %v, want %v", err, readBoom)
	}
	if _, err := hoststore.NewAccount(readState).ReadJournal(t.Context(), restore.KindCatalog); !errors.Is(err, readBoom) {
		t.Errorf("ReadJournal err = %v, want %v", err, readBoom)
	}
	if _, err := hoststore.NewAccount(readState).ReadEntrySightings(t.Context()); !errors.Is(err, readBoom) {
		t.Errorf("ReadEntrySightings err = %v, want %v", err, readBoom)
	}

	writeState := hoststore.New(failingHost{Host: synctest.Host{Root: vault}, writeErr: writeBoom})
	if err := hoststore.NewAccount(writeState).WritePin(t.Context(), "sync.example", []byte("k")); !errors.Is(err, writeBoom) {
		t.Errorf("WritePin write err = %v, want %v", err, writeBoom)
	}
	if err := hoststore.NewAccount(writeState).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog}); !errors.Is(err, writeBoom) {
		t.Errorf("WriteJournal write err = %v, want %v", err, writeBoom)
	}
	if err := hoststore.NewAccount(writeState).WriteEntrySightings(t.Context(), map[string]int64{"a": 1}); !errors.Is(err, writeBoom) {
		t.Errorf("WriteEntrySightings write err = %v, want %v", err, writeBoom)
	}
}

func TestReadPin_SkipsVaultWithoutMatchingNonEmptyKey(t *testing.T) {
	first := hosttest.CreateOnDisk(t, "first", nil)
	second := hosttest.CreateOnDisk(t, "second", nil)
	if err := hoststore.NewAccount(newState(first)).WritePin(t.Context(), "other.example", []byte("other")); err != nil {
		t.Fatal(err)
	}
	if err := hoststore.NewAccount(newState(second)).WritePin(t.Context(), "sync.example", []byte("wanted")); err != nil {
		t.Fatal(err)
	}
	state := newState(first, second)

	got, err := hoststore.NewAccount(state).ReadPin(t.Context(), "sync.example")
	if err != nil || string(got) != "wanted" {
		t.Fatalf("ReadPin = %q, %v, want wanted", got, err)
	}
	missing, err := hoststore.NewAccount(state).ReadPin(t.Context(), "none.example")
	if err != nil || missing != nil {
		t.Fatalf("ReadPin missing = %v, %v, want nil", missing, err)
	}
}

func TestWritePin_FailsWhenNoFolderExists(t *testing.T) {
	only := hosttest.CreateOnDisk(t, "only", nil)
	state := hoststore.New(failingHost{Host: synctest.Host{Root: only}, writeErr: host.ErrNotExist})

	err := hoststore.NewAccount(state).WritePin(t.Context(), "sync.example", []byte("key"))
	if !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Fatalf("err = %v, want ErrNoVaults", err)
	}
}

func TestWriteJournal_WritesToSingleVault(t *testing.T) {
	state := newState(hosttest.CreateOnDisk(t, "first", nil))
	want := restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{[]byte("a")}}

	if err := hoststore.NewAccount(state).WriteJournal(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	got, err := hoststore.NewAccount(state).ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil || len(got.Entries) != 1 || string(got.Entries[0]) != "a" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestReadJournal_KeepsFirstLongestCopyOnTie(t *testing.T) {
	first := hosttest.CreateOnDisk(t, "first", nil)
	second := hosttest.CreateOnDisk(t, "second", nil)
	if err := hoststore.NewAccount(newState(first)).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{[]byte("first")}}); err != nil {
		t.Fatal(err)
	}
	if err := hoststore.NewAccount(newState(second)).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{[]byte("second")}}); err != nil {
		t.Fatal(err)
	}
	state := newState(first, second)

	got, err := hoststore.NewAccount(state).ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil || len(got.Entries) != 1 || string(got.Entries[0]) != "first" {
		t.Fatalf("got %+v, %v, want first", got, err)
	}
}

func TestReadEntrySightings_SkipsVaultWithoutFileAndPicksEarliest(t *testing.T) {
	empty := hosttest.CreateOnDisk(t, "empty", nil)
	first := hosttest.CreateOnDisk(t, "first", nil)
	second := hosttest.CreateOnDisk(t, "second", nil)
	if err := hoststore.NewAccount(newState(first)).WriteEntrySightings(t.Context(), map[string]int64{"a": 200, "b": 50}); err != nil {
		t.Fatal(err)
	}
	if err := hoststore.NewAccount(newState(second)).WriteEntrySightings(t.Context(), map[string]int64{"a": 100, "b": 300}); err != nil {
		t.Fatal(err)
	}
	state := newState(empty, first, second)

	got, err := hoststore.NewAccount(state).ReadEntrySightings(t.Context())
	if err != nil || got["a"] != 100 || got["b"] != 50 {
		t.Fatalf("got %v, %v, want a=100 b=50", got, err)
	}
}

func TestWriteEntrySightings_FailsWhenNoFolderExists(t *testing.T) {
	only := hosttest.CreateOnDisk(t, "only", nil)
	state := hoststore.New(failingHost{Host: synctest.Host{Root: only}, writeErr: host.ErrNotExist})

	err := hoststore.NewAccount(state).WriteEntrySightings(t.Context(), map[string]int64{"a": 1})
	if !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Fatalf("err = %v, want ErrNoVaults", err)
	}
}

func TestAccountWrites_FailWithErrNoVaultsWhenHostHasNoVaults(t *testing.T) {
	state := hoststore.New(failingHost{emptyVaults: true})
	if err := hoststore.NewAccount(state).WritePin(t.Context(), "sync.example", []byte("k")); !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Errorf("WritePin err = %v, want ErrNoVaults", err)
	}
	if err := hoststore.NewAccount(state).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog}); !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Errorf("WriteJournal err = %v, want ErrNoVaults", err)
	}
	if err := hoststore.NewAccount(state).WriteEntrySightings(t.Context(), map[string]int64{"a": 1}); !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Errorf("WriteEntrySightings err = %v, want ErrNoVaults", err)
	}
}
