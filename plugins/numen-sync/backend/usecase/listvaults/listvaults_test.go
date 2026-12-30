package listvaults

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/syncphase"
	domaintransfer "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type fakeStatus struct {
	device syncphase.Device
	err    error
}

func (s *fakeStatus) Execute(context.Context) (syncphase.Device, error) { return s.device, s.err }

type rig struct {
	status   *fakeStatus
	host     *fakeHost
	state    *fakeState
	progress *fakeProgress
	crypto   *fakeCrypto
	moves    *fakeTransfers
	deps     Deps
}

func newRig() *rig {
	r := &rig{
		status: &fakeStatus{device: syncphase.Device{HasIdentity: true, IsChosen: true, IsReachable: true}},
		host:   &fakeHost{absents: map[domain.VaultID]*fakeAbsent{}},
		state: &fakeState{
			links: map[domain.VaultID]vaultlink.Link{}, linkErrs: map[domain.VaultID]error{},
			records: map[domain.VaultID][]domaintransfer.FileRecord{}, recordErrs: map[domain.VaultID]error{},
		},
		progress: &fakeProgress{statuses: map[domain.VaultID]ports.Status{}, statusErrs: map[domain.VaultID]error{}},
		crypto:   &fakeCrypto{},
		moves:    &fakeTransfers{moved: map[domain.VaultID]int64{}, pending: map[domain.VaultID]int64{}},
	}
	r.deps = Deps{
		Status: r.status, Host: r.host, Links: r.state, Records: r.state, Statuses: r.progress, Crypto: r.crypto,
		Pending: nil, Downloads: nil, Uploads: nil, Transfers: r.moves, Failures: nil,
	}
	return r
}

func TestListVaults_SortsClassifiesAndPopulatesFields(t *testing.T) {
	t.Parallel()
	r := newRig()

	remoteHex := "0102030405060708090a0b0c0d0e0f10"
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
	r.moves.moved["v-a"], r.moves.pending["v-a"] = 1200, 5000
	r.deps.Pending = &fakePausedStore{
		pending: map[domain.VaultID]*domaintransfer.PausedRemovals{
			"v-a": {
				Direction: domaintransfer.DirectionSend,
				Files:     []domaintransfer.Removal{{Path: "a.md"}, {Path: "b.md"}},
				Tracked:   10,
			},
			"v-a0": {
				Direction: domaintransfer.DirectionSend,
				Files:     []domaintransfer.Removal{{Path: "c.md"}},
				Tracked:   10,
				Answer:    &domaintransfer.Answer{Choice: domaintransfer.ChoiceKeep},
			},
		},
	}

	listing, err := NewListVaults(r.deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	listed := listing.Vaults
	wantOrder := []domain.VaultID{"v-a0", "v-a1", "v-foreign", "v-plain", "v-a", "v-b", "v-recv", "v-copy"}
	gotOrder := make([]domain.VaultID, len(listed))
	byID := map[domain.VaultID]Vault{}
	for i, v := range listed {
		gotOrder[i] = v.Local.ID
		byID[v.Local.ID] = v
	}
	if !slices.Equal(gotOrder, wantOrder) {
		t.Fatalf("order = %v, want %v", gotOrder, wantOrder)
	}

	va := byID["v-a"]
	if va.State != StateConnected || va.RemoteID != remoteHex || !va.Status.LastSyncedAt.Equal(syncedAt) ||
		va.Status.ConflictCount != 3 || !va.Progress.Syncing || va.Progress.TotalBytes != 5000 || va.Progress.SyncedBytes != 1200 ||
		va.Paused == nil || va.Paused.Count != 2 || va.Paused.Tracked != 10 || va.Paused.Direction != domaintransfer.DirectionSend {
		t.Errorf("v-a = %+v, want connected, conflicts=3, 1200 of 5000 bytes moved, paused=2/10/send", va)
	}

	vCopy := byID["v-copy"]
	if vCopy.State != StateCopy || vCopy.RemoteID != "" || vCopy.Paused != nil {
		t.Errorf("v-copy = %+v, want StateCopy with empty RemoteID", vCopy)
	}

	if byID["v-foreign"].State != StateNotConnected {
		t.Errorf("v-foreign.State = %q, want notConnected", byID["v-foreign"].State)
	}

	if answered := byID["v-a0"]; answered.State != StateConnected || answered.Paused != nil {
		t.Errorf("v-a0 = %+v, want connected with no pause: its pause is answered", answered)
	}

	vRecv := byID["v-recv"]
	if vRecv.State != StateReceived || vRecv.RemoteID != "" || !vRecv.Status.LastSyncedAt.IsZero() || vRecv.Status.ConflictCount != 1 {
		t.Errorf("v-recv = %+v, want StateReceived with empty RemoteID and zero LastSyncedAt, conflicts=1", vRecv)
	}

	vPlain := byID["v-plain"]
	if vPlain.State != StateNotConnected || vPlain.Local.Name != "Local" || vPlain.Local.Path != "/local" {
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

	t.Run("status", func(t *testing.T) {
		t.Parallel()
		r := newRig()
		r.status.err = boom
		if _, err := NewListVaults(r.deps).Execute(t.Context()); !errors.Is(err, boom) {
			t.Errorf("status err = %v, want boom", err)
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

			listing, err := NewListVaults(r.deps).Execute(t.Context())
			if err != nil {
				t.Fatalf("Execute: %v, want the vaults listed", err)
			}
			vaults := listing.Vaults
			if len(vaults) != 2 || vaults[0].Local.ID != "v1" || !errors.Is(vaults[0].Problem, boom) {
				t.Fatalf("vaults = %+v, want v1 listed with the problem %v", vaults, boom)
			}
			if vaults[1].Problem != nil || vaults[1].State != StateConnected || vaults[1].Status.ConflictCount != 2 {
				t.Errorf("v2 = %+v, want it connected with its 2 conflicts and no problem", vaults[1])
			}
		})
	}
}

type fakeFailures map[domain.VaultID]string

func (f fakeFailures) GetFailure(id domain.VaultID) (string, map[string]string) {
	if f[id] == "" {
		return "", nil
	}
	return f[id], map[string]string{"minutes": "2"}
}

func TestListVaults_ReturnsTheFailureOfEachSyncedVault(t *testing.T) {
	t.Parallel()
	r := newRig()
	r.host.vaults = []domain.Vault{{ID: "v1", Name: "Garden"}, {ID: "v2", Name: "Plain"}, {ID: "v3", Name: "Recipes"}}
	r.state.links["v1"] = vaultlink.Link{RemoteVaultID: "0102"}
	r.state.links["v3"] = vaultlink.Link{RemoteVaultID: "0304"}
	r.deps.Failures = fakeFailures{"v1": "health.serverBusyWait", "v2": "health.serverBusyWait"}

	listing, err := NewListVaults(r.deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	garden, plain, recipes := listing.Vaults[0], listing.Vaults[1], listing.Vaults[2]
	if garden.Failure.Text != "health.serverBusyWait" || garden.Failure.Params["minutes"] != "2" {
		t.Errorf("Garden = %q %v, want the failure of its pass", garden.Failure.Text, garden.Failure.Params)
	}
	if plain.Failure.Text != "" || recipes.Failure.Text != "" {
		t.Errorf("failures = %q of a vault that is not synced, %q of one that did not fail, want none", plain.Failure.Text, recipes.Failure.Text)
	}
}

func getPhases(listing DeviceVaults) map[domain.VaultID]syncphase.Phase {
	phases := map[domain.VaultID]syncphase.Phase{}
	for _, one := range listing.Vaults {
		phases[one.Local.ID] = one.Phase
	}
	return phases
}

func TestListVaults_ReturnsOnePhaseForEachVaultAndOneForAll(t *testing.T) {
	t.Parallel()
	r := newRig()
	r.host.vaults = []domain.Vault{{ID: "groceries", Name: "Groceries"}, {ID: "recipes", Name: "Recipes"}, {ID: "garden", Name: "Garden"}, {ID: "copy", Name: "Garden copy"}, {ID: "plain", Name: "Plain"}}
	r.state.links["groceries"] = vaultlink.Link{RemoteVaultID: "0102"}
	r.state.links["recipes"] = vaultlink.Link{RemoteVaultID: "0304"}
	r.state.links["garden"] = vaultlink.Link{RemoteVaultID: "0506"}
	r.state.links["copy"] = vaultlink.Link{RemoteVaultID: "0506"}
	r.progress.statuses["groceries"] = ports.Status{IsKeyPending: true}
	r.progress.statuses["recipes"] = ports.Status{ConflictCount: 1}
	list := NewListVaults(r.deps)

	listing, err := list.Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := map[domain.VaultID]syncphase.Phase{
		"groceries": syncphase.UpdatingKey, "recipes": syncphase.Conflict, "garden": syncphase.Synced, "copy": syncphase.None, "plain": syncphase.None,
	}
	if got := getPhases(listing); !maps.Equal(got, want) || listing.Phase != syncphase.UpdatingKey {
		t.Errorf("phases = %v and %q for all, want %v and %q", got, listing.Phase, want, syncphase.UpdatingKey)
	}

	r.status.device.IsReachable = false
	listing, err = list.Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute with the server away: %v", err)
	}
	want = map[domain.VaultID]syncphase.Phase{
		"groceries": syncphase.Waiting, "recipes": syncphase.Waiting, "garden": syncphase.Waiting, "copy": syncphase.None, "plain": syncphase.None,
	}
	if got := getPhases(listing); !maps.Equal(got, want) || listing.Phase != syncphase.Waiting {
		t.Errorf("phases with the server away = %v and %q for all, want %v and %q", got, listing.Phase, want, syncphase.Waiting)
	}
}

func TestListVaults_IgnoresAReceivedVaultInThePhaseOfAll(t *testing.T) {
	t.Parallel()
	r := newRig()
	r.host.vaults = []domain.Vault{{ID: "shared", Name: "Shared"}, {ID: "recipes", Name: "Recipes"}}
	r.state.links["shared"] = vaultlink.Link{Kind: vaultlink.KindReceived, RemoteVaultID: "0102"}
	r.state.links["recipes"] = vaultlink.Link{RemoteVaultID: "0304"}
	r.progress.statuses["shared"] = ports.Status{ConflictCount: 1}

	listing, err := NewListVaults(r.deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := getPhases(listing)["shared"]; got != syncphase.Conflict || listing.Phase != syncphase.Synced {
		t.Errorf("the received vault is in %q and all in %q, want %q and %q", got, listing.Phase, syncphase.Conflict, syncphase.Synced)
	}
}

func TestListVaults_CountsAVaultWhoseLinkCannotBeReadInThePhaseOfAll(t *testing.T) {
	t.Parallel()
	r := newRig()
	r.host.vaults = []domain.Vault{{ID: "recipes", Name: "Recipes"}}
	r.state.linkErrs["recipes"] = errors.New("the link cannot be read")

	listing, err := NewListVaults(r.deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := getPhases(listing)["recipes"]; got != syncphase.Conflict || listing.Phase != syncphase.Conflict {
		t.Errorf("the vault is in %q and all in %q, want both in %q", got, listing.Phase, syncphase.Conflict)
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

	r.moves.moved[id], r.moves.pending[id] = 10, 30
	moving, err := NewListVaults(r.deps).getProgress(t.Context(), id)
	if err != nil {
		t.Fatalf("getProgress moving: %v", err)
	}
	if !moving.Syncing || moving.SyncedBytes != 10 || moving.TotalBytes != 30 {
		t.Errorf("progress while bytes move = %+v, want Syncing=true SyncedBytes=10 TotalBytes=30", moving)
	}

	r.moves.moved[id] = 30
	moved, err := NewListVaults(r.deps).getProgress(t.Context(), id)
	if err != nil {
		t.Fatalf("getProgress moved: %v", err)
	}
	if moved.Syncing {
		t.Errorf("progress once every byte moved = %+v, want Syncing=false", moved)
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
