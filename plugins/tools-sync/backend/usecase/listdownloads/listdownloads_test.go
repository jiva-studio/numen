package listdownloads_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listdownloads"
)

const (
	vaultEmpty domain.VaultID = "vault-empty"
	vaultA     domain.VaultID = "vault-a"
	vaultB     domain.VaultID = "vault-b"
)

type absent struct {
	ports.Absent
	files []host.AbsentFile
	err   error
	calls int
}

func (a *absent) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	a.calls++
	return a.files, a.err
}

type vaults struct {
	ports.Host
	list   []domain.Vault
	err    error
	absent map[domain.VaultID]*absent
}

func (v *vaults) GetVaults(context.Context) ([]domain.Vault, error) { return v.list, v.err }

func (v *vaults) GetAbsent(id domain.VaultID) ports.Absent { return v.absent[id] }

type entries struct {
	byVault map[domain.VaultID][]transfer.DownloadEntry
	errs    map[domain.VaultID]error
}

func (e entries) ReadDownloads(_ context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	return e.byVault[id], e.errs[id]
}

func (entries) WriteDownloads(context.Context, domain.VaultID, []transfer.DownloadEntry) error {
	return nil
}

func received(header []byte, nextChunk uint64) int64 {
	return int64(len(header))*10 + checkedint.ClampUint64ToInt64(nextChunk)*100
}

func TestListDownloads_ListsTheDownloadsOfEveryVaultAndAsksNoAbsentFilesOfAVaultWithNone(t *testing.T) {
	empty := &absent{}
	h := &vaults{
		list: []domain.Vault{{ID: vaultEmpty}, {ID: vaultA}, {ID: vaultB}},
		absent: map[domain.VaultID]*absent{
			vaultEmpty: empty,
			vaultA:     {files: []host.AbsentFile{{Path: "a.bin", Size: 1000}}},
			vaultB:     {files: []host.AbsentFile{{Path: "b.bin", Size: 2500}}},
		},
	}
	use := listdownloads.NewListDownloads(listdownloads.Deps{
		Host: h, GetReceivedBytes: received,
		Entries: entries{byVault: map[domain.VaultID][]transfer.DownloadEntry{
			vaultA: {{Path: "a.bin", Header: []byte("hdr-a"), NextChunk: 3}, {Path: "unlisted.bin", Header: []byte("hdr-u"), NextChunk: 1}},
			vaultB: {{Path: "b.bin", Header: []byte("hdr-b"), NextChunk: 5}},
		}},
	})

	got, err := use.Execute(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	want := []listdownloads.Download{
		{Vault: vaultA, Path: "a.bin", Bytes: 350, Total: 1000},
		{Vault: vaultA, Path: "unlisted.bin", Bytes: 150, Total: 0},
		{Vault: vaultB, Path: "b.bin", Bytes: 550, Total: 2500},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("downloads = %+v, want %+v", got, want)
	}
	if empty.calls != 0 {
		t.Errorf("absent files of a vault with no download were listed %d times, want 0", empty.calls)
	}
}

func TestListDownloads_ReturnsTheErrorOfTheStepThatFailed(t *testing.T) {
	failure := errors.New("failed")
	for name, tc := range map[string]struct {
		host    *vaults
		entries entries
	}{
		"the vaults cannot be listed": {host: &vaults{err: failure}},
		"the downloads cannot be read": {
			host:    &vaults{list: []domain.Vault{{ID: vaultA}}},
			entries: entries{errs: map[domain.VaultID]error{vaultA: failure}},
		},
		"the absent files cannot be listed": {
			host:    &vaults{list: []domain.Vault{{ID: vaultA}}, absent: map[domain.VaultID]*absent{vaultA: {err: failure}}},
			entries: entries{byVault: map[domain.VaultID][]transfer.DownloadEntry{vaultA: {{Path: "a.bin"}}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			use := listdownloads.NewListDownloads(listdownloads.Deps{Host: tc.host, Entries: tc.entries, GetReceivedBytes: received})

			got, err := use.Execute(t.Context())

			if !errors.Is(err, failure) || got != nil {
				t.Errorf("Execute() = %v, %v, want nil, %v", got, err, failure)
			}
		})
	}
}
