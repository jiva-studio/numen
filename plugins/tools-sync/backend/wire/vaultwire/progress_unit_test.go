package vaultwire

import (
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	domaintransfer "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
)

func TestProgress_SetProgressCountsOnDemandSyncedPendingAndSyncing(t *testing.T) {
	t.Parallel()
	vaults, h, st, _, lock, _, _, _, _, _, _ := newVaultWireRig()
	id := domain.VaultID("v1")

	h.absents[id] = &fakeAbsent{
		files: []host.AbsentFile{
			{Path: "ondemand-idle.md", Size: 300},
			{Path: "ondemand-waiting.md", Size: 400},
			{Path: "ondemand-neg.md", Size: -10},
			{Path: "unconfirmed.md", Size: 999},
			{Path: "unconfirmed-waiting.md", Size: 888},
		},
	}
	st.records[id] = []domaintransfer.FileRecord{
		{Path: "synced-blob.md", HeadRev: []byte{1}, BlobSize: 200, Size: 50},
		{Path: "synced-plain.md", HeadRev: []byte{2}, BlobSize: 0, Size: 80},
		{Path: "synced-neg.md", HeadRev: []byte{3}, BlobSize: 0, Size: -20},
		{Path: "ondemand-idle.md", HeadRev: []byte{4}, BlobSize: 999},
		{Path: "ondemand-waiting.md", HeadRev: []byte{5}, BlobSize: 888},
		{Path: "ondemand-neg.md", HeadRev: []byte{6}, BlobSize: 777},
		{Path: "unconfirmed.md", HeadRev: nil, BlobSize: 50},
		{Path: "unconfirmed-waiting.md", HeadRev: nil, BlobSize: 10},
	}
	vaults.SetTransfers(
		&fakeDownloads{entries: map[domain.VaultID][]domaintransfer.DownloadEntry{
			id: {{Path: "ondemand-waiting.md"}, {Path: "both.md"}},
		}},
		&fakeUploads{entries: map[domain.VaultID][]domaintransfer.UploadEntry{
			id: {{Path: "unconfirmed-waiting.md"}, {Path: "both.md"}},
		}},
	)

	var one api.Vault
	if err := vaults.setProgress(t.Context(), id, &one); err != nil {
		t.Fatalf("setProgress: %v", err)
	}
	if one.OnDemandFiles != 2 || one.OnDemandBytes != 700 || one.SyncedBytes != 340 ||
		one.PendingFiles != 4 || one.TotalBytes != 1040 || !one.Syncing {
		t.Errorf("progress = %+v, want OnDemandFiles=2 OnDemandBytes=700 SyncedBytes=340 PendingFiles=4 TotalBytes=1040 Syncing=true", one)
	}

	// Without waiting transfers, Syncing follows locker state.
	vaults.SetTransfers(nil, nil)
	h.absents[id] = &fakeAbsent{}
	st.records[id] = nil

	var idle api.Vault
	if err := vaults.setProgress(t.Context(), id, &idle); err != nil {
		t.Fatalf("setProgress idle: %v", err)
	}
	if idle.Syncing || idle.PendingFiles != 0 || idle.TotalBytes != 0 {
		t.Errorf("idle progress = %+v, want Syncing=false PendingFiles=0 TotalBytes=0", idle)
	}

	lock.locked[id] = true
	var locked api.Vault
	if err := vaults.setProgress(t.Context(), id, &locked); err != nil {
		t.Fatalf("setProgress locked: %v", err)
	}
	if !locked.Syncing {
		t.Error("locked progress.Syncing = false, want true")
	}
}

func TestProgress_SetProgressErrorPaths(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	id := domain.VaultID("v1")

	// ListAbsentFiles error.
	v1, h1, _, _, _, _, _, _, _, _, _ := newVaultWireRig()
	h1.absents[id] = &fakeAbsent{err: boom}
	var out api.Vault
	if err := v1.setProgress(t.Context(), id, &out); !errors.Is(err, boom) {
		t.Errorf("ListAbsentFiles err = %v, want boom", err)
	}

	// ReadRecords error.
	v2, _, st2, _, _, _, _, _, _, _, _ := newVaultWireRig()
	st2.recordErrs[id] = boom
	if err := v2.setProgress(t.Context(), id, &out); !errors.Is(err, boom) {
		t.Errorf("ReadRecords err = %v, want boom", err)
	}

	// ReadDownloads error.
	v3, _, _, _, _, _, _, _, _, _, _ := newVaultWireRig()
	v3.SetTransfers(&fakeDownloads{err: boom}, nil)
	if err := v3.setProgress(t.Context(), id, &out); !errors.Is(err, boom) {
		t.Errorf("ReadDownloads err = %v, want boom", err)
	}

	// ReadUploads error.
	v4, _, _, _, _, _, _, _, _, _, _ := newVaultWireRig()
	v4.SetTransfers(nil, &fakeUploads{err: boom})
	if err := v4.setProgress(t.Context(), id, &out); !errors.Is(err, boom) {
		t.Errorf("ReadUploads err = %v, want boom", err)
	}
}

func TestProgress_SetCloudTotals(t *testing.T) {
	t.Parallel()
	idA := []byte{0x01, 0x02}
	idB := []byte{0x03, 0x04}
	idC := []byte{0x05, 0x06}
	hexA := hex.EncodeToString(idA)
	hexB := hex.EncodeToString(idB)
	hexC := hex.EncodeToString(idC)

	// Nil Cloud is a no-op.
	nilCloud := &VaultList{deps: syncvault.Deps{Cloud: nil}}
	listed := []api.Vault{{Syncing: true, RemoteID: hexA, TotalBytes: 100}}
	nilCloud.setCloudTotals(t.Context(), listed)
	if listed[0].TotalBytes != 100 {
		t.Errorf("nil cloud modified TotalBytes = %d, want 100", listed[0].TotalBytes)
	}

	// No vault syncing with a RemoteID skips GetUsage entirely.
	cl := &fakeCloudVaults{usage: []vaultlink.VaultUsage{{VaultID: idA, UsedBytes: 500}}}
	vl := &VaultList{deps: syncvault.Deps{Cloud: cl}}
	noSync := []api.Vault{
		{Syncing: true, RemoteID: "", TotalBytes: 100},
		{Syncing: false, RemoteID: hexA, TotalBytes: 100},
	}
	vl.setCloudTotals(t.Context(), noSync)
	if cl.usageCall != 0 || noSync[0].TotalBytes != 100 || noSync[1].TotalBytes != 100 {
		t.Errorf("noSync usageCall=%d totals=%+v, want 0 calls and unchanged totals", cl.usageCall, noSync)
	}

	// GetUsage error leaves TotalBytes unchanged.
	cl.err = errors.New("usage unavailable")
	errCase := []api.Vault{{Syncing: true, RemoteID: hexA, TotalBytes: 100}}
	vl.setCloudTotals(t.Context(), errCase)
	if cl.usageCall != 1 || errCase[0].TotalBytes != 100 {
		t.Errorf("errCase usageCall=%d total=%d, want 1 call and TotalBytes=100", cl.usageCall, errCase[0].TotalBytes)
	}
	cl.err = nil

	// GetUsage updates only syncing vaults with RemoteID using max(TotalBytes, usage).
	cl.usage = []vaultlink.VaultUsage{
		{VaultID: idA, UsedBytes: 500},
		{VaultID: idB, UsedBytes: 400},
		{VaultID: idC, UsedBytes: 800},
	}
	mixed := []api.Vault{
		{Syncing: true, RemoteID: hexA, TotalBytes: 100},
		{Syncing: true, RemoteID: hexB, TotalBytes: 900},
		{Syncing: false, RemoteID: hexC, TotalBytes: 100},
		{Syncing: true, RemoteID: "", TotalBytes: 100},
	}
	vl.setCloudTotals(t.Context(), mixed)
	if mixed[0].TotalBytes != 500 || mixed[1].TotalBytes != 900 || mixed[2].TotalBytes != 100 || mixed[3].TotalBytes != 100 {
		t.Errorf("mixed totals = [%d %d %d %d], want [500 900 100 100]",
			mixed[0].TotalBytes, mixed[1].TotalBytes, mixed[2].TotalBytes, mixed[3].TotalBytes)
	}
}
