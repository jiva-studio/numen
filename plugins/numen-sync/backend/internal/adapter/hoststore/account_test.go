package hoststore_test

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
)

func selectVault(from *storetest.Host, id domain.VaultID) *storetest.Host {
	one := storetest.NewHost(id)
	one.Stores[id] = from.Stores[id]
	return one
}

func TestAVaultWithNoJournalFileHasAnEmptyJournal(t *testing.T) {
	state := hoststore.New(storetest.NewHost("first"))

	journal, err := hoststore.NewAccount(state).ReadJournal(t.Context(), restore.KindCatalog)

	if err != nil || len(journal.Entries) != 0 || journal.Kind != restore.KindCatalog {
		t.Fatalf("got %+v, %v", journal, err)
	}
}

func TestWriteJournal_SkipsMissingFolders(t *testing.T) {
	vaults := storetest.NewHost("first", "missing")
	vaults.Stores["missing"].Fail(host.ErrNotExist)
	state := hoststore.New(vaults)
	want := restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{[]byte("a")}}

	if err := hoststore.NewAccount(state).WriteJournal(t.Context(), want); err != nil {
		t.Fatalf("a vault whose folder is gone failed the write: %v", err)
	}

	got, err := hoststore.NewAccount(state).ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil || len(got.Entries) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if len(vaults.Stores["first"].Files["journal-catalog.json"]) == 0 {
		t.Errorf("the folder has the files %v, want journal-catalog.json", slices.Collect(maps.Keys(vaults.Stores["first"].Files)))
	}
}

func TestWritePin_SkipsMissingFolders(t *testing.T) {
	vaults := storetest.NewHost("first", "missing")
	vaults.Stores["missing"].Fail(host.ErrNotExist)
	state := hoststore.New(vaults)

	if err := hoststore.NewAccount(state).WritePin(t.Context(), "sync.example", []byte("key")); err != nil {
		t.Fatalf("a vault whose folder is gone failed the write: %v", err)
	}

	got, err := hoststore.NewAccount(state).ReadPin(t.Context(), "sync.example")
	if err != nil || string(got) != "key" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestWriteJournal_FailsWhenNoFolderExists(t *testing.T) {
	only := storetest.NewHost("only")
	only.Stores["only"].Fail(host.ErrNotExist)

	err := hoststore.NewAccount(hoststore.New(only)).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: nil})

	if err == nil {
		t.Fatal("a journal kept nowhere must be an error")
	}
}

func TestWritePin_ConcurrentWrites(t *testing.T) {
	state := hoststore.New(storetest.NewHost("first"))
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

func TestAccountOperations_PropagateVaultListErrors(t *testing.T) {
	boom := errors.New("list vaults failed")
	vaults := storetest.NewHost()
	vaults.VaultsErr = boom
	state := hoststore.New(vaults)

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
}

func TestAccountOperations_PropagateStoreReadAndWriteErrors(t *testing.T) {
	readBoom := errors.New("read failed")
	writeBoom := errors.New("write failed")

	unreadable := storetest.NewHost("first")
	unreadable.Stores["first"].ReadErr = readBoom
	readState := hoststore.New(unreadable)
	if _, err := hoststore.NewAccount(readState).ReadPin(t.Context(), "sync.example"); !errors.Is(err, readBoom) {
		t.Errorf("ReadPin err = %v, want %v", err, readBoom)
	}
	if err := hoststore.NewAccount(readState).WritePin(t.Context(), "sync.example", []byte("k")); !errors.Is(err, readBoom) {
		t.Errorf("WritePin read err = %v, want %v", err, readBoom)
	}
	if _, err := hoststore.NewAccount(readState).ReadJournal(t.Context(), restore.KindCatalog); !errors.Is(err, readBoom) {
		t.Errorf("ReadJournal err = %v, want %v", err, readBoom)
	}

	readOnly := storetest.NewHost("first")
	readOnly.Stores["first"].WriteErr = writeBoom
	writeState := hoststore.New(readOnly)
	if err := hoststore.NewAccount(writeState).WritePin(t.Context(), "sync.example", []byte("k")); !errors.Is(err, writeBoom) {
		t.Errorf("WritePin write err = %v, want %v", err, writeBoom)
	}
	if err := hoststore.NewAccount(writeState).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog}); !errors.Is(err, writeBoom) {
		t.Errorf("WriteJournal write err = %v, want %v", err, writeBoom)
	}
}

func TestReadPin_SkipsVaultWithoutMatchingNonEmptyKey(t *testing.T) {
	both := storetest.NewHost("first", "second")
	if err := hoststore.NewAccount(hoststore.New(selectVault(both, "first"))).WritePin(t.Context(), "other.example", []byte("other")); err != nil {
		t.Fatal(err)
	}
	if err := hoststore.NewAccount(hoststore.New(selectVault(both, "second"))).WritePin(t.Context(), "sync.example", []byte("wanted")); err != nil {
		t.Fatal(err)
	}
	state := hoststore.New(both)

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
	only := storetest.NewHost("only")
	only.Stores["only"].WriteErr = host.ErrNotExist
	state := hoststore.New(only)

	err := hoststore.NewAccount(state).WritePin(t.Context(), "sync.example", []byte("key"))
	if !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Fatalf("err = %v, want ErrNoVaults", err)
	}
}

func TestWriteJournal_WritesToSingleVault(t *testing.T) {
	state := hoststore.New(storetest.NewHost("first"))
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
	both := storetest.NewHost("first", "second")
	if err := hoststore.NewAccount(hoststore.New(selectVault(both, "first"))).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{[]byte("first")}}); err != nil {
		t.Fatal(err)
	}
	if err := hoststore.NewAccount(hoststore.New(selectVault(both, "second"))).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog, Entries: [][]byte{[]byte("second")}}); err != nil {
		t.Fatal(err)
	}
	state := hoststore.New(both)

	got, err := hoststore.NewAccount(state).ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil || len(got.Entries) != 1 || string(got.Entries[0]) != "first" {
		t.Fatalf("got %+v, %v, want first", got, err)
	}
}

func TestAccountWrites_FailWithErrNoVaultsWhenHostHasNoVaults(t *testing.T) {
	state := hoststore.New(storetest.NewHost())
	if err := hoststore.NewAccount(state).WritePin(t.Context(), "sync.example", []byte("k")); !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Errorf("WritePin err = %v, want ErrNoVaults", err)
	}
	if err := hoststore.NewAccount(state).WriteJournal(t.Context(), restore.Journal{Kind: restore.KindCatalog}); !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Errorf("WriteJournal err = %v, want ErrNoVaults", err)
	}
}
