package hoststore_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"sync/atomic"
	"testing"

	sdkhost "github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

func TestLinksAndRemovals_ReturnTheErrorOfReadingTheStore(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	id := vault.Vault().ID
	failed := errors.New("the store cannot be read")
	state := hoststore.New(failingHost{Host: synctest.Host{Root: vault}, readErr: failed})
	links := hoststore.NewLinks(state)

	if uploads, err := links.ReadUploads(t.Context(), id); uploads != nil || !errors.Is(err, failed) {
		t.Errorf("ReadUploads() = (%v, %v), want %v", uploads, err, failed)
	}
	if downloads, err := links.ReadDownloads(t.Context(), id); downloads != nil || !errors.Is(err, failed) {
		t.Errorf("ReadDownloads() = (%v, %v), want %v", downloads, err, failed)
	}
	if files, err := links.ReadUnrestoredFiles(t.Context(), id); files != nil || !errors.Is(err, failed) {
		t.Errorf("ReadUnrestoredFiles() = (%v, %v), want %v", files, err, failed)
	}
	if pending, err := hoststore.NewRemovals(state).ReadPending(t.Context(), id); pending != nil || !errors.Is(err, failed) {
		t.Errorf("ReadPending() = (%v, %v), want %v", pending, err, failed)
	}
	if rows, err := hoststore.NewAccount(state).ReadOwnedShares(t.Context()); rows != nil || !errors.Is(err, failed) {
		t.Errorf("ReadOwnedShares() = (%v, %v), want %v", rows, err, failed)
	}
	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), nil); !errors.Is(err, failed) {
		t.Errorf("WriteOwnedShares() = %v, want %v", err, failed)
	}
}

func TestReadPending_ReturnsNothingForAVaultWithNoPausedRemovals(t *testing.T) {
	state, _, id := newVault(t)

	if pending, err := hoststore.NewRemovals(state).ReadPending(t.Context(), id); pending != nil || err != nil {
		t.Errorf("ReadPending() = (%+v, %v), want (nil, nil)", pending, err)
	}
}

// secondListingHost fails the listings of the vaults after the first.
type secondListingHost struct {
	ports.Host
	listings *atomic.Int64
	err      error
}

func (h secondListingHost) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	if h.listings.Add(1) > 1 {
		return nil, h.err
	}
	return h.Host.GetVaults(ctx)
}

func TestWriteOwnedShares_ReturnsTheErrorOfListingTheVaultsToWriteTo(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	failed := errors.New("the vaults cannot be listed")
	state := hoststore.New(secondListingHost{Host: synctest.Host{Root: vault}, listings: &atomic.Int64{}, err: failed})

	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), nil); !errors.Is(err, failed) {
		t.Errorf("WriteOwnedShares() = %v, want %v", err, failed)
	}
}

func TestWriteOwnedShares_FailsWhenNoVaultKeepsTheCopy(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	state := hoststore.New(failingHost{Host: synctest.Host{Root: vault}, writeErr: sdkhost.ErrNotExist})

	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), nil); !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Errorf("WriteOwnedShares() = %v, want %v", err, vaultlink.ErrNoVaults)
	}
}

func TestWriteOwnedShares_ReturnsTheErrorOfWritingTheCopy(t *testing.T) {
	vault := hosttest.CreateOnDisk(t, vaultName, nil)
	failed := errors.New("the store cannot be written")
	state := hoststore.New(failingHost{Host: synctest.Host{Root: vault}, writeErr: failed})

	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), nil); !errors.Is(err, failed) {
		t.Errorf("WriteOwnedShares() = %v, want %v", err, failed)
	}
}

func TestWriteOwnedShares_WritesTheCopyIntoEveryVault(t *testing.T) {
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	first, second := hosttest.CreateOnDisk(t, "first", nil), hosttest.CreateOnDisk(t, "second", nil)
	row := sealOwnedShare(t, keys, bytes.Repeat([]byte{7}, 16), 4)

	if err := hoststore.NewAccount(newState(first, second)).WriteOwnedShares(t.Context(), []share.OwnedShare{row}); err != nil {
		t.Fatal(err)
	}
	for _, vault := range []*hosttest.Vault{first, second} {
		rows, err := hoststore.NewAccount(hoststore.New(synctest.Host{Root: vault})).ReadOwnedShares(t.Context())
		if err != nil || len(rows) != 1 || rows[0].Version != 4 {
			t.Errorf("rows of %s = %+v, %v, want the row at version 4", vault.Vault().Name, rows, err)
		}
	}
}

func TestWriteOwnedShares_ReplacesTheRowOfAShareListedAfterTheFirstWithOneOfTheSameOrAHigherVersion(t *testing.T) {
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	state := newState(hosttest.CreateOnDisk(t, "first", nil))
	account := hoststore.NewAccount(state)
	food, books := bytes.Repeat([]byte{7}, 16), bytes.Repeat([]byte{8}, 16)
	if err := account.WriteOwnedShares(t.Context(), []share.OwnedShare{sealOwnedShare(t, keys, food, 6), sealOwnedShare(t, keys, books, 2)}); err != nil {
		t.Fatal(err)
	}
	again := sealOwnedShare(t, keys, books, 2)
	again.HeadID = []byte("head of the second write")

	if err := account.WriteOwnedShares(t.Context(), []share.OwnedShare{again}); err != nil {
		t.Fatal(err)
	}
	rows, err := account.ReadOwnedShares(t.Context())
	if err != nil || len(rows) != 2 || !bytes.Equal(rows[1].HeadID, again.HeadID) {
		t.Fatalf("rows = %+v, %v, want Food and the row of Books written last", rows, err)
	}
	if err := account.WriteOwnedShares(t.Context(), []share.OwnedShare{sealOwnedShare(t, keys, books, 3)}); err != nil {
		t.Fatal(err)
	}
	if rows, err := account.ReadOwnedShares(t.Context()); err != nil || len(rows) != 2 || rows[1].Version != 3 {
		t.Errorf("rows = %+v, %v, want Food and Books at version 3", rows, err)
	}
}

// forgetHost fails the listing of the absent files, the removal of one, or the deletion of the files of the store as a
// vault whose folder is gone does.
type forgetHost struct {
	ports.Host
	listErr   error
	removeErr error
	isGone    bool
}

func (h forgetHost) GetAbsent(id domain.VaultID) ports.Absent {
	return forgetAbsent{Absent: h.Host.GetAbsent(id), err: h.listErr}
}

func (h forgetHost) GetTransfers(id domain.VaultID) ports.Transfers {
	return forgetTransfers{Transfers: h.Host.GetTransfers(id), err: h.removeErr}
}

func (h forgetHost) Store(id domain.VaultID) ports.Store {
	return goneStore{Store: h.Host.Store(id), isGone: h.isGone}
}

type forgetAbsent struct {
	ports.Absent
	err error
}

func (a forgetAbsent) ListAbsentFiles(ctx context.Context) ([]sdkhost.AbsentFile, error) {
	if a.err != nil {
		return nil, a.err
	}
	return a.Absent.ListAbsentFiles(ctx)
}

type forgetTransfers struct {
	ports.Transfers
	err error
}

func (t forgetTransfers) RemoveFile(ctx context.Context, path string, baseline *domain.FileStat) (sdkhost.RemoveFileResult, error) {
	if t.err != nil {
		return sdkhost.RemoveFileResult{}, t.err
	}
	return t.Transfers.RemoveFile(ctx, path, baseline)
}

type goneStore struct {
	ports.Store
	isGone bool
}

func (s goneStore) Delete(ctx context.Context, name string) error {
	if s.isGone {
		return sdkhost.ErrNotExist
	}
	return s.Store.Delete(ctx, name)
}

func newForgetVault(t *testing.T, edge forgetHost) (*hoststore.Links, domain.VaultID) {
	t.Helper()
	state, host, id := newVault(t)
	listed := []sdkhost.AbsentFile{{Path: "Lecture.mp3", Size: 4, ModTime: synctest.GetStart(), Hash: domain.HashContent([]byte("song"))}}
	if err := host.GetAbsent(id).PutAbsentFiles(t.Context(), listed); err != nil {
		t.Fatal(err)
	}
	if err := hoststore.NewLinks(state).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	edge.Host = host
	return hoststore.NewLinks(hoststore.New(edge)), id
}

func TestForgetVault_ReturnsTheErrorOfTheAbsentFilesAndKeepsTheLink(t *testing.T) {
	failed := errors.New("the host refuses")
	for name, edge := range map[string]forgetHost{
		"list":   {listErr: failed},
		"remove": {removeErr: failed},
	} {
		t.Run(name, func(t *testing.T) {
			links, id := newForgetVault(t, edge)

			if err := links.ForgetVault(t.Context(), id); !errors.Is(err, failed) {
				t.Fatalf("ForgetVault() = %v, want %v", err, failed)
			}
			if _, err := links.ReadLink(t.Context(), id); err != nil {
				t.Errorf("ReadLink() after the failed forget = %v, want the link kept", err)
			}
		})
	}
}

func TestForgetVault_SucceedsWhenTheAbsentFileAndTheStoreFilesDoNotExist(t *testing.T) {
	links, id := newForgetVault(t, forgetHost{removeErr: sdkhost.ErrNotExist, isGone: true})

	if err := links.ForgetVault(t.Context(), id); err != nil {
		t.Errorf("ForgetVault() = %v, want nil", err)
	}
}

func TestForgetVault_WritesAFileOfTheSameContentAgainAfterIt(t *testing.T) {
	state, writes, id := newStateWithCounter(t)
	links := hoststore.NewLinks(state)
	uploads := []transfer.UploadEntry{{Path: "Lecture.mp3", PlainSize: 4}}
	if err := links.WriteUploads(t.Context(), id, uploads); err != nil {
		t.Fatal(err)
	}
	if err := links.ForgetVault(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	before := writes.Load()

	if err := links.WriteUploads(t.Context(), id, uploads); err != nil {
		t.Fatal(err)
	}
	if writes.Load() != before+1 {
		t.Errorf("writes = %d, want the uploads written again after the forget", writes.Load()-before)
	}
	if got, err := links.ReadUploads(t.Context(), id); err != nil || len(got) != 1 {
		t.Errorf("ReadUploads() = %+v, %v, want the upload", got, err)
	}
}

func TestWithServer_KeepsAnAddressItCannotNormalize(t *testing.T) {
	state, _, id := newVault(t)
	if err := hoststore.NewLinks(state.WithServer("sync.example")).WriteLink(t.Context(), id, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}

	if _, err := hoststore.NewLinks(state).ReadLink(t.Context(), id); !errors.Is(err, vaultlink.ErrOtherServer) {
		t.Errorf("ReadLink() with no server = %v, want %v", err, vaultlink.ErrOtherServer)
	}
	if link, err := hoststore.NewLinks(state.WithServer("sync.example")).ReadLink(t.Context(), id); err != nil || link.Server != "sync.example" {
		t.Errorf("ReadLink() = (%+v, %v), want the link of sync.example", link, err)
	}
}
