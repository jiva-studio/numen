package hoststore_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	sdkhost "github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
)

func TestLinksAndRemovals_ReturnTheErrorOfReadingTheStore(t *testing.T) {
	state, host := newVault()
	failed := errors.New("the store cannot be read")
	host.Stores[vaultID].ReadErr = failed
	links := hoststore.NewLinks(state)

	if uploads, err := links.ReadUploads(t.Context(), vaultID); uploads != nil || !errors.Is(err, failed) {
		t.Errorf("ReadUploads() = (%v, %v), want %v", uploads, err, failed)
	}
	if downloads, err := links.ReadDownloads(t.Context(), vaultID); downloads != nil || !errors.Is(err, failed) {
		t.Errorf("ReadDownloads() = (%v, %v), want %v", downloads, err, failed)
	}
	if files, err := links.ReadUnrestoredFiles(t.Context(), vaultID); files != nil || !errors.Is(err, failed) {
		t.Errorf("ReadUnrestoredFiles() = (%v, %v), want %v", files, err, failed)
	}
	if pending, err := hoststore.NewRemovals(state).ReadPending(t.Context(), vaultID); pending != nil || !errors.Is(err, failed) {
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
	state, _ := newVault()

	if pending, err := hoststore.NewRemovals(state).ReadPending(t.Context(), vaultID); pending != nil || err != nil {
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
	failed := errors.New("the vaults cannot be listed")
	state := hoststore.New(secondListingHost{Host: storetest.NewHost(vaultID), listings: &atomic.Int64{}, err: failed})

	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), nil); !errors.Is(err, failed) {
		t.Errorf("WriteOwnedShares() = %v, want %v", err, failed)
	}
}

func TestWriteOwnedShares_FailsWhenNoVaultKeepsTheCopy(t *testing.T) {
	state, host := newVault()
	host.Stores[vaultID].WriteErr = sdkhost.ErrNotExist

	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), nil); !errors.Is(err, vaultlink.ErrNoVaults) {
		t.Errorf("WriteOwnedShares() = %v, want %v", err, vaultlink.ErrNoVaults)
	}
}

func TestWriteOwnedShares_ReturnsTheErrorOfWritingTheCopy(t *testing.T) {
	state, host := newVault()
	failed := errors.New("the store cannot be written")
	host.Stores[vaultID].WriteErr = failed

	if err := hoststore.NewAccount(state).WriteOwnedShares(t.Context(), nil); !errors.Is(err, failed) {
		t.Errorf("WriteOwnedShares() = %v, want %v", err, failed)
	}
}

func TestWriteOwnedShares_WritesTheCopyIntoEveryVault(t *testing.T) {
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	host := storetest.NewHost("first", "second")
	row := sealOwnedShare(t, keys, bytes.Repeat([]byte{7}, 16), 4)

	if err := hoststore.NewAccount(hoststore.New(host)).WriteOwnedShares(t.Context(), []share.OwnedShare{row}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []domain.VaultID{"first", "second"} {
		rows, err := hoststore.NewAccount(hoststore.New(selectVault(host, id))).ReadOwnedShares(t.Context())
		if err != nil || len(rows) != 1 || rows[0].Version != 4 {
			t.Errorf("rows of %s = %+v, %v, want the row at version 4", id, rows, err)
		}
	}
}

func TestWriteOwnedShares_ReplacesTheRowOfAShareListedAfterTheFirstWithOneOfTheSameOrAHigherVersion(t *testing.T) {
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	state, _ := newVault()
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

// forgetHost is the host of a vault that lists absent files. It records the paths of the removals.
type forgetHost struct {
	*storetest.Host
	listed    []sdkhost.AbsentFile
	listErr   error
	removed   []string
	removeErr error
}

func (h *forgetHost) GetAbsent(domain.VaultID) ports.Absent { return forgetAbsent{host: h} }

func (h *forgetHost) GetTransfers(domain.VaultID) ports.Transfers { return forgetTransfers{host: h} }

type forgetAbsent struct {
	ports.Absent
	host *forgetHost
}

func (a forgetAbsent) ListAbsentFiles(context.Context) ([]sdkhost.AbsentFile, error) {
	return a.host.listed, a.host.listErr
}

type forgetTransfers struct {
	ports.Transfers
	host *forgetHost
}

func (t forgetTransfers) RemoveFile(_ context.Context, path string, _ *domain.FileStat) (sdkhost.RemoveFileResult, error) {
	t.host.removed = append(t.host.removed, path)
	return sdkhost.RemoveFileResult{}, t.host.removeErr
}

func newForgetVault(t *testing.T) (*hoststore.Links, *forgetHost) {
	t.Helper()
	host := &forgetHost{Host: storetest.NewHost(vaultID), listed: []sdkhost.AbsentFile{{Path: "Lecture.mp3"}, {Path: "Trips/Map.pdf"}}}
	links := hoststore.NewLinks(hoststore.New(host))
	if err := links.WriteLink(t.Context(), vaultID, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}
	return links, host
}

func TestForgetVault_RemovesTheAbsentFilesAndNoOtherFile(t *testing.T) {
	links, host := newForgetVault(t)

	if err := links.ForgetVault(t.Context(), vaultID); err != nil {
		t.Fatal(err)
	}

	if want := []string{"Lecture.mp3", "Trips/Map.pdf"}; !slices.Equal(host.removed, want) {
		t.Errorf("removed files = %q, want %q", host.removed, want)
	}
	if files := host.Stores[vaultID].Files; len(files) != 0 {
		t.Errorf("store files = %q, want none", files)
	}
}

func TestForgetVault_ReturnsTheErrorOfTheAbsentFilesAndKeepsTheLink(t *testing.T) {
	failed := errors.New("the host refuses")
	for name, fail := range map[string]func(*forgetHost){
		"list":   func(host *forgetHost) { host.listErr = failed },
		"remove": func(host *forgetHost) { host.removeErr = failed },
	} {
		t.Run(name, func(t *testing.T) {
			links, host := newForgetVault(t)
			fail(host)

			if err := links.ForgetVault(t.Context(), vaultID); !errors.Is(err, failed) {
				t.Fatalf("ForgetVault() = %v, want %v", err, failed)
			}
			if _, err := links.ReadLink(t.Context(), vaultID); err != nil {
				t.Errorf("ReadLink() after the failed forget = %v, want the link kept", err)
			}
		})
	}
}

func TestForgetVault_SucceedsWhenTheAbsentFileAndTheStoreFilesDoNotExist(t *testing.T) {
	links, host := newForgetVault(t)
	host.removeErr = sdkhost.ErrNotExist
	host.Stores[vaultID].DeleteErr = sdkhost.ErrNotExist

	if err := links.ForgetVault(t.Context(), vaultID); err != nil {
		t.Errorf("ForgetVault() = %v, want nil", err)
	}
}

func TestForgetVault_WritesAFileOfTheSameContentAgainAfterIt(t *testing.T) {
	state, host := newVault()
	links := hoststore.NewLinks(state)
	uploads := []transfer.UploadEntry{{Path: "Lecture.mp3", PlainSize: 4}}
	if err := links.WriteUploads(t.Context(), vaultID, uploads); err != nil {
		t.Fatal(err)
	}
	if err := links.ForgetVault(t.Context(), vaultID); err != nil {
		t.Fatal(err)
	}
	before := host.Stores[vaultID].WriteCount

	if err := links.WriteUploads(t.Context(), vaultID, uploads); err != nil {
		t.Fatal(err)
	}
	if got := host.Stores[vaultID].WriteCount - before; got != 1 {
		t.Errorf("writes = %d, want the uploads written again after the forget", got)
	}
	if got, err := links.ReadUploads(t.Context(), vaultID); err != nil || len(got) != 1 {
		t.Errorf("ReadUploads() = %+v, %v, want the upload", got, err)
	}
}

func TestWithServer_KeepsAnAddressItCannotNormalize(t *testing.T) {
	state, _ := newVault()
	if err := hoststore.NewLinks(state.WithServer("sync.example")).WriteLink(t.Context(), vaultID, vaultlink.Link{RemoteVaultID: "00"}); err != nil {
		t.Fatal(err)
	}

	if _, err := hoststore.NewLinks(state).ReadLink(t.Context(), vaultID); !errors.Is(err, vaultlink.ErrOtherServer) {
		t.Errorf("ReadLink() with no server = %v, want %v", err, vaultlink.ErrOtherServer)
	}
	if link, err := hoststore.NewLinks(state.WithServer("sync.example")).ReadLink(t.Context(), vaultID); err != nil || link.Server != "sync.example" {
		t.Errorf("ReadLink() = (%+v, %v), want the link of sync.example", link, err)
	}
}
