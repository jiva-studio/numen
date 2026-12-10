package listvaults

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	domaintransfer "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type rig struct {
	host     *fakeHost
	state    *fakeState
	progress *fakeProgress
	locker   *fakeLocker
	crypto   *fakeCrypto
	cloud    *fakeCloudVaults
	deps     Deps
}

func newRig() *rig {
	r := &rig{
		host: &fakeHost{absents: map[domain.VaultID]*fakeAbsent{}},
		state: &fakeState{
			links: map[domain.VaultID]vaultlink.Link{}, linkErrs: map[domain.VaultID]error{},
			records: map[domain.VaultID][]domaintransfer.FileRecord{}, recordErrs: map[domain.VaultID]error{},
		},
		progress: &fakeProgress{statuses: map[domain.VaultID]ports.Status{}, statusErrs: map[domain.VaultID]error{}},
		locker:   &fakeLocker{locked: map[domain.VaultID]bool{}},
		crypto:   &fakeCrypto{},
		cloud:    &fakeCloudVaults{},
	}
	r.deps = Deps{
		Host: r.host, Links: r.state, Records: r.state, Statuses: r.progress, Crypto: r.crypto, Locker: r.locker, Cloud: r.cloud,
		Pending: nil, Downloads: nil, Uploads: nil,
	}
	return r
}

func TestListVaults_SortsClassifiesAndPopulatesFields(t *testing.T) {
	t.Parallel()
	r := newRig()

	remoteHex := "0102030405060708090a0b0c0d0e0f10"
	remoteBytes, err := hex.DecodeString(remoteHex)
	if err != nil {
		t.Fatal(err)
	}
	foreignHex := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	r.host.vaults = []domain.Vault{
		{ID: "v-copy", Name: "Zeta", Path: "/zeta"},
		{ID: "v-b", Name: "Notes", Path: "/notes-b"},
		{ID: "v-a", Name: "Notes", Path: "/notes-a"},
		{ID: "v-a1", Name: "A1", Path: "/a1"},
		{ID: "v-a0", Name: "A", Path: "/a"},
		{ID: "v-foreign", Name: "Foreign", Path: "/foreign"},
		{ID: "v-recv", Name: "Shared", Path: "/shared"},
		{ID: "v-plain", Name: "Local", Path: "/local"},
	}

	r.state.links["v-a"] = vaultlink.Link{RemoteVaultID: remoteHex, SealedKey: []byte("own-key")}
	r.state.links["v-copy"] = vaultlink.Link{RemoteVaultID: remoteHex, SealedKey: []byte("own-key")}
	r.state.links["v-foreign"] = vaultlink.Link{RemoteVaultID: foreignHex, SealedKey: []byte("foreign-key")}
	r.state.links["v-recv"] = vaultlink.Link{Kind: vaultlink.KindReceived, RemoteVaultID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	r.state.links["v-a0"] = vaultlink.Link{RemoteVaultID: "11111111111111111111111111111111", SealedKey: []byte("transient-err")}

	r.crypto.openFn = func(_, sealed []byte) ([]byte, error) {
		switch {
		case bytes.Equal(sealed, []byte("foreign-key")):
			return nil, sessiondomain.ErrCannotOpen
		case bytes.Equal(sealed, []byte("transient-err")):
			return nil, errors.New("temporary crypto error")
		default:
			return make([]byte, 32), nil
		}
	}

	syncedAt := time.Date(2026, 3, 15, 14, 30, 0, 0, time.UTC)
	r.progress.statuses["v-a"] = ports.Status{LastSyncedAt: syncedAt, ConflictCount: 3}
	r.progress.statuses["v-recv"] = ports.Status{LastSyncedAt: time.Time{}, ConflictCount: 1}
	r.locker.locked["v-a"] = true
	r.cloud.usage = []vaultlink.VaultUsage{{VaultID: remoteBytes, UsedBytes: 5000}}
	r.deps.Pending = &fakePausedStore{
		pending: map[domain.VaultID]*domaintransfer.PausedRemovals{
			"v-a": {
				Direction: domaintransfer.DirectionSend,
				Files:     []domaintransfer.Removal{{Path: "a.md"}, {Path: "b.md"}},
				Tracked:   10,
			},
		},
	}

	listed, err := NewListVaults(r.deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	wantOrder := []domain.VaultID{"v-a0", "v-a1", "v-foreign", "v-plain", "v-a", "v-b", "v-recv", "v-copy"}
	gotOrder := make([]domain.VaultID, len(listed))
	byID := map[domain.VaultID]Vault{}
	for i, v := range listed {
		gotOrder[i] = v.ID
		byID[v.ID] = v
	}
	if !slices.Equal(gotOrder, wantOrder) {
		t.Fatalf("order = %v, want %v", gotOrder, wantOrder)
	}

	va := byID["v-a"]
	if va.State != StateConnected || va.RemoteID != remoteHex || !va.Status.LastSyncedAt.Equal(syncedAt) ||
		va.Status.ConflictCount != 3 || !va.Progress.Syncing || va.Progress.TotalBytes != 5000 ||
		va.Paused == nil || va.Paused.Count != 2 || va.Paused.Tracked != 10 || va.Paused.Direction != domaintransfer.DirectionSend {
		t.Errorf("v-a = %+v, want connected, conflicts=3, cloud total=5000, paused=2/10/send", va)
	}

	vCopy := byID["v-copy"]
	if vCopy.State != StateCopy || vCopy.RemoteID != "" || vCopy.Paused != nil {
		t.Errorf("v-copy = %+v, want StateCopy with empty RemoteID", vCopy)
	}

	if byID["v-foreign"].State != StateNotConnected {
		t.Errorf("v-foreign.State = %q, want notConnected", byID["v-foreign"].State)
	}

	if byID["v-a0"].State != StateConnected {
		t.Errorf("v-a0.State = %q, want connected", byID["v-a0"].State)
	}

	vRecv := byID["v-recv"]
	if vRecv.State != StateReceived || vRecv.RemoteID != "" || !vRecv.Status.LastSyncedAt.IsZero() || vRecv.Status.ConflictCount != 1 {
		t.Errorf("v-recv = %+v, want StateReceived with empty RemoteID and zero LastSyncedAt, conflicts=1", vRecv)
	}

	vPlain := byID["v-plain"]
	if vPlain.State != StateNotConnected || vPlain.Name != "Local" || vPlain.Path != "/local" {
		t.Errorf("v-plain = %+v, want notConnected Local /local", vPlain)
	}
}

func TestListVaults_ErrorPaths(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")

	t.Run("host", func(t *testing.T) {
		t.Parallel()
		r := newRig()
		r.host.err = boom
		if _, err := NewListVaults(r.deps).Execute(t.Context()); !errors.Is(err, boom) {
			t.Errorf("GetVaults err = %v, want boom", err)
		}
	})
}

func TestListVaults_ListsAVaultWhoseStateCannotBeReadWithTheProblemAndTheOtherVaultsAsTheyAre(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	cases := map[string]func(r *rig){
		"link":     func(r *rig) { r.state.linkErrs["v1"] = boom },
		"status":   func(r *rig) { r.progress.statusErrs["v1"] = boom },
		"progress": func(r *rig) { r.host.absents["v1"] = &fakeAbsent{err: boom} },
		"pending":  func(r *rig) { r.deps.Pending = &fakePausedStore{readErrs: map[domain.VaultID]error{"v1": boom}} },
	}
	for name, breakFirst := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig()
			r.host.vaults = []domain.Vault{{ID: "v1", Name: "A"}, {ID: "v2", Name: "B"}}
			r.state.links["v1"] = vaultlink.Link{RemoteVaultID: "0102"}
			r.state.links["v2"] = vaultlink.Link{RemoteVaultID: "0304"}
			r.progress.statuses["v2"] = ports.Status{ConflictCount: 2}
			breakFirst(r)

			vaults, err := NewListVaults(r.deps).Execute(t.Context())
			if err != nil {
				t.Fatalf("Execute: %v, want the vaults listed", err)
			}
			if len(vaults) != 2 || vaults[0].ID != "v1" || vaults[0].Problem != "boom" {
				t.Fatalf("vaults = %+v, want v1 listed with the problem %q", vaults, "boom")
			}
			if vaults[1].Problem != "" || vaults[1].State != StateConnected || vaults[1].Status.ConflictCount != 2 {
				t.Errorf("v2 = %+v, want it connected with its 2 conflicts and no problem", vaults[1])
			}
		})
	}
}

func TestListVaults_FailsWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	r := newRig()
	r.host.vaults = []domain.Vault{{ID: "v1", Name: "A"}}
	r.state.links["v1"] = vaultlink.Link{RemoteVaultID: "0102"}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r.state.linkErrs["v1"] = ctx.Err()

	if _, err := NewListVaults(r.deps).Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Execute = %v, want %v", err, context.Canceled)
	}
}

func TestListVaults_GetProgressCountsOnDemandSyncedPendingAndSyncing(t *testing.T) {
	t.Parallel()
	r := newRig()
	id := domain.VaultID("v1")

	r.host.absents[id] = &fakeAbsent{
		files: []host.AbsentFile{
			{Path: "ondemand-idle.md", Size: 300},
			{Path: "ondemand-waiting.md", Size: 400},
			{Path: "ondemand-neg.md", Size: -10},
			{Path: "unconfirmed.md", Size: 999},
			{Path: "unconfirmed-waiting.md", Size: 888},
		},
	}
	r.state.records[id] = []domaintransfer.FileRecord{
		{Path: "synced-blob.md", HeadRev: []byte{1}, BlobSize: 200, Size: 50},
		{Path: "synced-plain.md", HeadRev: []byte{2}, BlobSize: 0, Size: 80},
		{Path: "synced-neg.md", HeadRev: []byte{3}, BlobSize: 0, Size: -20},
		{Path: "ondemand-idle.md", HeadRev: []byte{4}, BlobSize: 999},
		{Path: "ondemand-waiting.md", HeadRev: []byte{5}, BlobSize: 888},
		{Path: "ondemand-neg.md", HeadRev: []byte{6}, BlobSize: 777},
		{Path: "unconfirmed.md", HeadRev: nil, BlobSize: 50},
		{Path: "unconfirmed-waiting.md", HeadRev: nil, BlobSize: 10},
	}
	r.deps.Downloads = &fakeDownloads{entries: map[domain.VaultID][]domaintransfer.DownloadEntry{
		id: {{Path: "ondemand-waiting.md"}, {Path: "both.md"}},
	}}
	r.deps.Uploads = &fakeUploads{entries: map[domain.VaultID][]domaintransfer.UploadEntry{
		id: {{Path: "unconfirmed-waiting.md"}, {Path: "both.md"}},
	}}

	one, err := NewListVaults(r.deps).getProgress(t.Context(), id)
	if err != nil {
		t.Fatalf("getProgress: %v", err)
	}
	if one.OnDemandFiles != 2 || one.OnDemandBytes != 700 || one.SyncedBytes != 340 ||
		one.PendingFiles != 4 || one.TotalBytes != 1040 || !one.Syncing {
		t.Errorf("progress = %+v, want OnDemandFiles=2 OnDemandBytes=700 SyncedBytes=340 PendingFiles=4 TotalBytes=1040 Syncing=true", one)
	}

	r.deps.Downloads, r.deps.Uploads = nil, nil
	r.host.absents[id] = &fakeAbsent{}
	r.state.records[id] = nil

	idle, err := NewListVaults(r.deps).getProgress(t.Context(), id)
	if err != nil {
		t.Fatalf("getProgress idle: %v", err)
	}
	if idle.Syncing || idle.PendingFiles != 0 || idle.TotalBytes != 0 {
		t.Errorf("idle progress = %+v, want Syncing=false PendingFiles=0 TotalBytes=0", idle)
	}

	r.locker.locked[id] = true
	locked, err := NewListVaults(r.deps).getProgress(t.Context(), id)
	if err != nil {
		t.Fatalf("getProgress locked: %v", err)
	}
	if !locked.Syncing {
		t.Error("locked progress.Syncing = false, want true")
	}
}

func TestListVaults_GetProgressErrorPaths(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	id := domain.VaultID("v1")

	t.Run("absent files", func(t *testing.T) {
		t.Parallel()
		r := newRig()
		r.host.absents[id] = &fakeAbsent{err: boom}
		if _, err := NewListVaults(r.deps).getProgress(t.Context(), id); !errors.Is(err, boom) {
			t.Errorf("ListAbsentFiles err = %v, want boom", err)
		}
	})

	t.Run("records", func(t *testing.T) {
		t.Parallel()
		r := newRig()
		r.state.recordErrs[id] = boom
		if _, err := NewListVaults(r.deps).getProgress(t.Context(), id); !errors.Is(err, boom) {
			t.Errorf("ReadRecords err = %v, want boom", err)
		}
	})

	t.Run("downloads", func(t *testing.T) {
		t.Parallel()
		r := newRig()
		r.deps.Downloads = &fakeDownloads{err: boom}
		if _, err := NewListVaults(r.deps).getProgress(t.Context(), id); !errors.Is(err, boom) {
			t.Errorf("ReadDownloads err = %v, want boom", err)
		}
	})

	t.Run("uploads", func(t *testing.T) {
		t.Parallel()
		r := newRig()
		r.deps.Uploads = &fakeUploads{err: boom}
		if _, err := NewListVaults(r.deps).getProgress(t.Context(), id); !errors.Is(err, boom) {
			t.Errorf("ReadUploads err = %v, want boom", err)
		}
	})
}

func TestListVaults_SetCloudTotals(t *testing.T) {
	t.Parallel()
	idA := []byte{0x01, 0x02}
	idB := []byte{0x03, 0x04}
	idC := []byte{0x05, 0x06}
	hexA := hex.EncodeToString(idA)
	hexB := hex.EncodeToString(idB)
	hexC := hex.EncodeToString(idC)

	nilCloud := NewListVaults(Deps{Cloud: nil})
	listed := []Vault{{RemoteID: hexA, Progress: domaintransfer.Progress{Syncing: true, TotalBytes: 100}}}
	nilCloud.setCloudTotals(t.Context(), listed)
	if listed[0].Progress.TotalBytes != 100 {
		t.Errorf("nil cloud modified TotalBytes = %d, want 100", listed[0].Progress.TotalBytes)
	}

	cl := &fakeCloudVaults{usage: []vaultlink.VaultUsage{{VaultID: idA, UsedBytes: 500}}}
	vl := NewListVaults(Deps{Cloud: cl})
	noSync := []Vault{
		{RemoteID: "", Progress: domaintransfer.Progress{Syncing: true, TotalBytes: 100}},
		{RemoteID: hexA, Progress: domaintransfer.Progress{Syncing: false, TotalBytes: 100}},
	}
	vl.setCloudTotals(t.Context(), noSync)
	if cl.usageCall != 0 || noSync[0].Progress.TotalBytes != 100 || noSync[1].Progress.TotalBytes != 100 {
		t.Errorf("noSync usageCall=%d totals=%+v, want 0 calls and unchanged totals", cl.usageCall, noSync)
	}

	cl.err = errors.New("usage unavailable")
	errCase := []Vault{{RemoteID: hexA, Progress: domaintransfer.Progress{Syncing: true, TotalBytes: 100}}}
	vl.setCloudTotals(t.Context(), errCase)
	if cl.usageCall != 1 || errCase[0].Progress.TotalBytes != 100 {
		t.Errorf("errCase usageCall=%d total=%d, want 1 call and TotalBytes=100", cl.usageCall, errCase[0].Progress.TotalBytes)
	}
	cl.err = nil

	cl.usage = []vaultlink.VaultUsage{
		{VaultID: idA, UsedBytes: 500},
		{VaultID: idB, UsedBytes: 400},
		{VaultID: idC, UsedBytes: 800},
	}
	mixed := []Vault{
		{RemoteID: hexA, Progress: domaintransfer.Progress{Syncing: true, TotalBytes: 100}},
		{RemoteID: hexB, Progress: domaintransfer.Progress{Syncing: true, TotalBytes: 900}},
		{RemoteID: hexC, Progress: domaintransfer.Progress{Syncing: false, TotalBytes: 100}},
		{RemoteID: "", Progress: domaintransfer.Progress{Syncing: true, TotalBytes: 100}},
	}
	vl.setCloudTotals(t.Context(), mixed)
	if mixed[0].Progress.TotalBytes != 500 || mixed[1].Progress.TotalBytes != 900 || mixed[2].Progress.TotalBytes != 100 || mixed[3].Progress.TotalBytes != 100 {
		t.Errorf("mixed totals = [%d %d %d %d], want [500 900 100 100]",
			mixed[0].Progress.TotalBytes, mixed[1].Progress.TotalBytes, mixed[2].Progress.TotalBytes, mixed[3].Progress.TotalBytes)
	}
}

type usageClock struct{ now time.Time }

func (c *usageClock) Now() time.Time                            { return c.now }
func (c *usageClock) Wait(context.Context, time.Duration) error { return nil }

func TestListVaults_SetCloudTotals_ReadsTheUsageOfTheServerAtMostEveryTenSeconds(t *testing.T) {
	t.Parallel()
	idA := []byte{0x01, 0x02}
	syncing := func() []Vault {
		return []Vault{{RemoteID: hex.EncodeToString(idA), Progress: domaintransfer.Progress{Syncing: true, TotalBytes: 100}}}
	}
	cl := &fakeCloudVaults{usage: []vaultlink.VaultUsage{{VaultID: idA, UsedBytes: 500}}}
	clock := &usageClock{now: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	vl := NewListVaults(Deps{Cloud: cl, Clock: clock})

	first := syncing()
	vl.setCloudTotals(t.Context(), first)
	clock.now = clock.now.Add(9 * time.Second)
	cl.usage = []vaultlink.VaultUsage{{VaultID: idA, UsedBytes: 700}}
	cached := syncing()
	vl.setCloudTotals(t.Context(), cached)
	if cl.usageCall != 1 || first[0].Progress.TotalBytes != 500 || cached[0].Progress.TotalBytes != 500 {
		t.Fatalf("usageCall=%d totals=%d,%d, want 1 call and 500 twice", cl.usageCall, first[0].Progress.TotalBytes, cached[0].Progress.TotalBytes)
	}

	clock.now = clock.now.Add(time.Second)
	fresh := syncing()
	vl.setCloudTotals(t.Context(), fresh)
	if cl.usageCall != 2 || fresh[0].Progress.TotalBytes != 700 {
		t.Errorf("usageCall=%d total=%d, want 2 calls and 700", cl.usageCall, fresh[0].Progress.TotalBytes)
	}
}
