package vaultwire

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	domaintransfer "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
)

type fakeAbsent struct {
	files []host.AbsentFile
	err   error
}

func (f *fakeAbsent) PutAbsentFiles(context.Context, []host.AbsentFile) error { return nil }
func (f *fakeAbsent) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	return f.files, f.err
}
func (f *fakeAbsent) FillFile(context.Context, string, string) error { return nil }
func (f *fakeAbsent) EvictFile(context.Context, string, string) error {
	return nil
}

type fakeFiles struct {
	changes []host.FileChange
	err     error
}

func (f *fakeFiles) StatFile(context.Context, string) (domain.FileStat, error) {
	return domain.FileStat{}, host.ErrNotExist
}
func (f *fakeFiles) Read(context.Context, string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, host.ErrNotExist
}
func (f *fakeFiles) Write(context.Context, string, []byte, domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}
func (f *fakeFiles) Create(context.Context, string, []byte) error { return nil }
func (f *fakeFiles) ListFileChanges(_ context.Context, q host.FileChangeQuery) (host.FileChangePage, error) {
	if f.err != nil {
		return host.FileChangePage{}, f.err
	}
	if q.Since.FeedID == "" {
		return host.FileChangePage{Next: host.FileChangeCursor{FeedID: "feed-1", Seq: 0}}, nil
	}
	return host.FileChangePage{Changes: f.changes, Next: host.FileChangeCursor{FeedID: "feed-1", Seq: 1}}, nil
}

type fakeHost struct {
	vaults  []domain.Vault
	err     error
	absents map[domain.VaultID]*fakeAbsent
	files   map[domain.VaultID]*fakeFiles
}

func (h *fakeHost) GetVaults(context.Context) ([]domain.Vault, error) {
	if h.err != nil {
		return nil, h.err
	}
	return slices.Clone(h.vaults), nil
}

func (h *fakeHost) GetFiles(id domain.VaultID) ports.Files {
	if f, ok := h.files[id]; ok {
		return f
	}
	return &fakeFiles{}
}

func (h *fakeHost) GetAbsent(id domain.VaultID) ports.Absent {
	if a, ok := h.absents[id]; ok {
		return a
	}
	return &fakeAbsent{}
}

func (h *fakeHost) GetTransfers(domain.VaultID) ports.Transfers { return nil }
func (h *fakeHost) Store(domain.VaultID) ports.Store            { return nil }

type fakeState struct {
	links      map[domain.VaultID]vaultlink.Link
	linkErrs   map[domain.VaultID]error
	records    map[domain.VaultID][]domaintransfer.FileRecord
	recordErrs map[domain.VaultID]error
}

func (s *fakeState) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err, ok := s.linkErrs[id]; ok {
		return vaultlink.Link{}, err
	}
	link, ok := s.links[id]
	if !ok {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (s *fakeState) WriteLink(_ context.Context, id domain.VaultID, link vaultlink.Link) error {
	if s.links == nil {
		s.links = map[domain.VaultID]vaultlink.Link{}
	}
	s.links[id] = link
	return nil
}

func (s *fakeState) UpdateLink(ctx context.Context, id domain.VaultID, change func(*vaultlink.Link) error) error {
	link, err := s.ReadLink(ctx, id)
	if err != nil {
		return err
	}
	if err := change(&link); err != nil {
		return err
	}
	return s.WriteLink(ctx, id, link)
}

func (s *fakeState) ReadRecords(_ context.Context, id domain.VaultID) ([]domaintransfer.FileRecord, error) {
	if err, ok := s.recordErrs[id]; ok {
		return nil, err
	}
	return s.records[id], nil
}

func (s *fakeState) WriteRecords(_ context.Context, id domain.VaultID, records []domaintransfer.FileRecord) error {
	if s.records == nil {
		s.records = map[domain.VaultID][]domaintransfer.FileRecord{}
	}
	s.records[id] = records
	return nil
}

type fakeProgress struct {
	statuses   map[domain.VaultID]ports.Status
	statusErrs map[domain.VaultID]error
}

func (p *fakeProgress) ReadStatus(_ context.Context, id domain.VaultID) (ports.Status, error) {
	if err, ok := p.statusErrs[id]; ok {
		return ports.Status{}, err
	}
	return p.statuses[id], nil
}

func (p *fakeProgress) WriteStatus(_ context.Context, id domain.VaultID, status ports.Status) error {
	if p.statuses == nil {
		p.statuses = map[domain.VaultID]ports.Status{}
	}
	p.statuses[id] = status
	return nil
}

func (p *fakeProgress) ReadSightings(context.Context, domain.VaultID) (map[string]note.FileSnapshot, error) {
	return nil, nil
}

func (p *fakeProgress) WriteSightings(context.Context, domain.VaultID, map[string]note.FileSnapshot) error {
	return nil
}

type fakeLocker struct {
	locked map[domain.VaultID]bool
	err    error
}

func (l *fakeLocker) LockVault(context.Context, domain.VaultID) (func(), error) {
	if l.err != nil {
		return nil, l.err
	}
	return func() {}, nil
}

func (l *fakeLocker) IsLocked(id domain.VaultID) bool { return l.locked[id] }

type fakeCrypto struct {
	openFn func(dataContext, sealed []byte) ([]byte, error)
}

func (c *fakeCrypto) SealData(_ context.Context, _, plain []byte) ([]byte, error) {
	return slices.Clone(plain), nil
}

func (c *fakeCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	if c.openFn != nil {
		return c.openFn(dataContext, sealed)
	}
	return slices.Clone(sealed), nil
}

type fakeIdentity struct {
	id  sessiondomain.Identity
	err error
}

func (i *fakeIdentity) GetPublicIdentity(context.Context) (sessiondomain.Identity, error) {
	return i.id, i.err
}

func (i *fakeIdentity) SignAsDevice(context.Context, []byte) ([]byte, error) {
	return make([]byte, 64), i.err
}

type fakeChain struct {
	chain []byte
	err   error
}

func (c *fakeChain) GetAccountChain(context.Context) ([]byte, error) { return c.chain, c.err }
func (c *fakeChain) SendAccountChain(context.Context) error          { return c.err }
func (c *fakeChain) AppendChain(_ context.Context, chain []byte) ([]byte, error) {
	return chain, c.err
}

type fakeCloudVaults struct {
	usage     []vaultlink.VaultUsage
	err       error
	usageCall int
}

func (c *fakeCloudVaults) GetUsage(context.Context) ([]vaultlink.VaultUsage, error) {
	c.usageCall++
	return c.usage, c.err
}

func (c *fakeCloudVaults) Delete(context.Context, []byte, []byte, []byte) error { return c.err }

type fakePausedStore struct {
	pending map[domain.VaultID]*domaintransfer.PausedRemovals
	readErr error
	deleted []domain.VaultID
}

func (p *fakePausedStore) ReadPending(_ context.Context, id domain.VaultID) (*domaintransfer.PausedRemovals, error) {
	if p.readErr != nil {
		return nil, p.readErr
	}
	return p.pending[id], nil
}

func (p *fakePausedStore) WritePending(_ context.Context, id domain.VaultID, state domaintransfer.PausedRemovals) error {
	if p.pending == nil {
		p.pending = map[domain.VaultID]*domaintransfer.PausedRemovals{}
	}
	copied := state
	p.pending[id] = &copied
	return nil
}

func (p *fakePausedStore) DeletePending(_ context.Context, id domain.VaultID) error {
	delete(p.pending, id)
	p.deleted = append(p.deleted, id)
	return nil
}

type fakeHealth struct {
	cleared []string
}

func (h *fakeHealth) Report(context.Context, health.Item) error { return nil }
func (h *fakeHealth) Clear(_ context.Context, key string) error {
	h.cleared = append(h.cleared, key)
	return nil
}

type fakeForgetter struct {
	forgotten []domain.VaultID
	err       error
}

func (f *fakeForgetter) ForgetVault(_ context.Context, id domain.VaultID) error {
	if f.err != nil {
		return f.err
	}
	f.forgotten = append(f.forgotten, id)
	return nil
}

type fakeHeads struct {
	heads map[string][]ports.Head
	err   error
}

func (h *fakeHeads) ListHeads(_ context.Context, remoteID string) ([]ports.Head, error) {
	if h.err != nil {
		return nil, h.err
	}
	return h.heads[remoteID], nil
}

type fakeCatalogAccess struct {
	entries []*vaultlink.CatalogEntry
	err     error
}

func (c *fakeCatalogAccess) GetEntries(context.Context) ([]*vaultlink.CatalogEntry, error) {
	return c.entries, c.err
}

func (c *fakeCatalogAccess) AppendEntry(context.Context, *vaultlink.CatalogEntry) (bool, error) {
	return true, c.err
}

type fakeCatalogFormat struct{}

func (fakeCatalogFormat) CheckEntry(*vaultlink.CatalogEntry) error { return nil }
func (fakeCatalogFormat) GetEntryID(entry *vaultlink.CatalogEntry) [32]byte {
	return [32]byte{byte(entry.Version)}
}
func (fakeCatalogFormat) GetEntryMessage(*vaultlink.CatalogEntry) []byte { return []byte("msg") }
func (fakeCatalogFormat) EncodeEntry(*vaultlink.CatalogEntry) ([]byte, error) {
	return []byte("encoded"), nil
}
func (fakeCatalogFormat) VerifySignature(_, _, _ []byte) bool { return true }

type fakeDownloads struct {
	entries map[domain.VaultID][]domaintransfer.DownloadEntry
	err     error
}

func (d *fakeDownloads) ReadDownloads(_ context.Context, id domain.VaultID) ([]domaintransfer.DownloadEntry, error) {
	if d.err != nil {
		return nil, d.err
	}
	return d.entries[id], nil
}

func (d *fakeDownloads) WriteDownloads(context.Context, domain.VaultID, []domaintransfer.DownloadEntry) error {
	return nil
}

type fakeUploads struct {
	entries map[domain.VaultID][]domaintransfer.UploadEntry
	err     error
}

func (u *fakeUploads) ReadUploads(_ context.Context, id domain.VaultID) ([]domaintransfer.UploadEntry, error) {
	if u.err != nil {
		return nil, u.err
	}
	return u.entries[id], nil
}

func (u *fakeUploads) WriteUploads(context.Context, domain.VaultID, []domaintransfer.UploadEntry) error {
	return nil
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeMirror struct{}

func (fakeMirror) ReadPin(context.Context, string) ([]byte, error) { return nil, nil }
func (fakeMirror) WritePin(context.Context, string, []byte) error  { return nil }
func (fakeMirror) ReadJournal(context.Context, restore.Kind) (restore.Journal, error) {
	return restore.Journal{}, nil
}
func (fakeMirror) WriteJournal(context.Context, restore.Journal) error { return nil }

func newTestChain(t *testing.T) ([]byte, []byte) {
	t.Helper()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatalf("NewRecoveryWords: %v", err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatalf("DeriveRecoveryKey: %v", err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatalf("NewAccountKeys: %v", err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatalf("NewDeviceKey: %v", err)
	}
	base, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatalf("NewChain: %v", err)
	}
	chain, err := base.AppendDevice(recovery, device.Public(), "laptop", at)
	if err != nil {
		t.Fatalf("AppendDevice: %v", err)
	}
	return chain.Bytes(), device.Public().Sign
}

func newVaultWireRig() (*Vaults, *fakeHost, *fakeState, *fakeProgress, *fakeLocker, *fakeCrypto, *fakeIdentity, *fakeChain, *fakeCloudVaults, *fakeForgetter, *fakeHeads) {
	h := &fakeHost{absents: map[domain.VaultID]*fakeAbsent{}, files: map[domain.VaultID]*fakeFiles{}}
	st := &fakeState{links: map[domain.VaultID]vaultlink.Link{}, linkErrs: map[domain.VaultID]error{}, records: map[domain.VaultID][]domaintransfer.FileRecord{}, recordErrs: map[domain.VaultID]error{}}
	prog := &fakeProgress{statuses: map[domain.VaultID]ports.Status{}, statusErrs: map[domain.VaultID]error{}}
	lock := &fakeLocker{locked: map[domain.VaultID]bool{}}
	cr := &fakeCrypto{}
	id := &fakeIdentity{}
	ch := &fakeChain{}
	cl := &fakeCloudVaults{}
	fg := &fakeForgetter{}
	hd := &fakeHeads{heads: map[string][]ports.Head{}}
	deps := syncvault.Deps{
		Host:     h,
		State:    st,
		Progress: prog,
		Locker:   lock,
		Crypto:   cr,
		Identity: id,
		Chain:    ch,
		Cloud:    cl,
		Forget:   fg,
	}
	return New(deps, hd), h, st, prog, lock, cr, id, ch, cl, fg, hd
}

func TestVaultList_ListVaultsSortsClassifiesAndPopulatesFields(t *testing.T) {
	t.Parallel()
	vaults, h, st, prog, lock, cr, _, _, cl, _, _ := newVaultWireRig()

	remoteHex := "0102030405060708090a0b0c0d0e0f10"
	remoteBytes, err := hex.DecodeString(remoteHex)
	if err != nil {
		t.Fatal(err)
	}
	foreignHex := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	// Out-of-order vaults, including same Name with different IDs and Name prefix ordering ("A" before "A1").
	h.vaults = []domain.Vault{
		{ID: "v-copy", Name: "Zeta", Path: "/zeta"},
		{ID: "v-b", Name: "Notes", Path: "/notes-b"},
		{ID: "v-a", Name: "Notes", Path: "/notes-a"},
		{ID: "v-a1", Name: "A1", Path: "/a1"},
		{ID: "v-a0", Name: "A", Path: "/a"},
		{ID: "v-foreign", Name: "Foreign", Path: "/foreign"},
		{ID: "v-recv", Name: "Shared", Path: "/shared"},
		{ID: "v-plain", Name: "Local", Path: "/local"},
	}

	st.links["v-a"] = vaultlink.Link{RemoteVaultID: remoteHex, SealedKey: []byte("own-key")}
	st.links["v-copy"] = vaultlink.Link{RemoteVaultID: remoteHex, SealedKey: []byte("own-key")}
	st.links["v-foreign"] = vaultlink.Link{RemoteVaultID: foreignHex, SealedKey: []byte("foreign-key")}
	st.links["v-recv"] = vaultlink.Link{Kind: vaultlink.KindReceived, RemoteVaultID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}
	// v-a0 has a non-ErrCannotOpen crypto error: IsKeyForeign returns (false, err), so vault stays StateConnected.
	st.links["v-a0"] = vaultlink.Link{RemoteVaultID: "11111111111111111111111111111111", SealedKey: []byte("transient-err")}

	cr.openFn = func(_, sealed []byte) ([]byte, error) {
		switch {
		case bytes.Equal(sealed, []byte("foreign-key")):
			return nil, sessiondomain.ErrCannotOpen
		case bytes.Equal(sealed, []byte("transient-err")):
			return nil, errors.New("temporary crypto error")
		default:
			return make([]byte, 32), nil
		}
	}

	syncedAt := time.Date(2026, 3, 15, 14, 30, 0, 0, time.FixedZone("UTC+2", 2*3600))
	prog.statuses["v-a"] = ports.Status{LastSyncedAt: syncedAt, ConflictCount: 3}
	prog.statuses["v-recv"] = ports.Status{LastSyncedAt: time.Time{}, ConflictCount: 1}
	lock.locked["v-a"] = true
	cl.usage = []vaultlink.VaultUsage{{VaultID: remoteBytes, UsedBytes: 5000}}

	paused := &fakePausedStore{
		pending: map[domain.VaultID]*domaintransfer.PausedRemovals{
			"v-a": {
				Direction: domaintransfer.DirectionSend,
				Files:     []domaintransfer.Removal{{Path: "a.md"}, {Path: "b.md"}},
				Tracked:   10,
			},
		},
	}
	vaults.SetDeletions(paused, nil)

	resp, err := vaults.ListVaults(t.Context(), api.ListVaultsRequest{})
	if err != nil {
		t.Fatalf("ListVaults: %v", err)
	}
	wantOrder := []string{"v-a0", "v-a1", "v-foreign", "v-plain", "v-a", "v-b", "v-recv", "v-copy"}
	gotOrder := make([]string, len(resp.Vaults))
	byID := map[string]api.Vault{}
	for i, v := range resp.Vaults {
		gotOrder[i] = v.ID
		byID[v.ID] = v
	}
	if !slices.Equal(gotOrder, wantOrder) {
		t.Fatalf("order = %v, want %v", gotOrder, wantOrder)
	}

	// Connected vault with status, paused deletions, and cloud total applied because it is syncing.
	va := byID["v-a"]
	if va.State != api.StateConnected || va.RemoteID != remoteHex || va.LastSyncedAt != "2026-03-15T12:30:00Z" ||
		va.ConflictCount != 3 || !va.Syncing || va.TotalBytes != 5000 ||
		va.PausedDeletions == nil || va.PausedDeletions.Count != 2 || va.PausedDeletions.Tracked != 10 || va.PausedDeletions.Direction != api.DirectionSend {
		t.Errorf("v-a = %+v, want connected with UTC RFC3339, conflicts=3, cloud total=5000, paused=2/10/send", va)
	}

	// Duplicate RemoteVaultID is StateCopy and returns early without status.
	vCopy := byID["v-copy"]
	if vCopy.State != api.StateCopy || vCopy.RemoteID != "" || vCopy.PausedDeletions != nil {
		t.Errorf("v-copy = %+v, want StateCopy with empty RemoteID", vCopy)
	}

	// Foreign key vault is StateNotConnected.
	if byID["v-foreign"].State != api.StateNotConnected {
		t.Errorf("v-foreign.State = %q, want notConnected", byID["v-foreign"].State)
	}

	// Non-ErrCannotOpen crypto error leaves vault StateConnected.
	if byID["v-a0"].State != api.StateConnected {
		t.Errorf("v-a0.State = %q, want connected", byID["v-a0"].State)
	}

	// Received share vault has StateReceived, empty RemoteID, empty LastSyncedAt for zero time, ConflictCount=1.
	vRecv := byID["v-recv"]
	if vRecv.State != api.StateReceived || vRecv.RemoteID != "" || vRecv.LastSyncedAt != "" || vRecv.ConflictCount != 1 {
		t.Errorf("v-recv = %+v, want StateReceived with empty RemoteID and LastSyncedAt, conflicts=1", vRecv)
	}

	// Unlinked vault has StateNotConnected and basic metadata.
	vPlain := byID["v-plain"]
	if vPlain.State != api.StateNotConnected || vPlain.Name != "Local" || vPlain.Path != "/local" {
		t.Errorf("v-plain = %+v, want notConnected Local /local", vPlain)
	}
}

func TestVaultList_ListVaultsErrorPaths(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")

	// Host.GetVaults error.
	v1, h1, _, _, _, _, _, _, _, _, _ := newVaultWireRig()
	h1.err = boom
	if _, err := v1.ListVaults(t.Context(), api.ListVaultsRequest{}); !errors.Is(err, boom) {
		t.Errorf("GetVaults err = %v, want boom", err)
	}

	// State.ReadLink non-ErrNotConnected error.
	v2, h2, st2, _, _, _, _, _, _, _, _ := newVaultWireRig()
	h2.vaults = []domain.Vault{{ID: "v1", Name: "A"}}
	st2.linkErrs["v1"] = boom
	if _, err := v2.ListVaults(t.Context(), api.ListVaultsRequest{}); !errors.Is(err, boom) {
		t.Errorf("ReadLink err = %v, want boom", err)
	}

	// Progress.ReadStatus error.
	v3, h3, st3, prog3, _, _, _, _, _, _, _ := newVaultWireRig()
	h3.vaults = []domain.Vault{{ID: "v1", Name: "A"}}
	st3.links["v1"] = vaultlink.Link{RemoteVaultID: "0102"}
	prog3.statusErrs["v1"] = boom
	if _, err := v3.ListVaults(t.Context(), api.ListVaultsRequest{}); !errors.Is(err, boom) {
		t.Errorf("ReadStatus err = %v, want boom", err)
	}

	// setProgress error (ListAbsentFiles error).
	v4, h4, st4, _, _, _, _, _, _, _, _ := newVaultWireRig()
	h4.vaults = []domain.Vault{{ID: "v1", Name: "A"}}
	st4.links["v1"] = vaultlink.Link{RemoteVaultID: "0102"}
	h4.absents["v1"] = &fakeAbsent{err: boom}
	if _, err := v4.ListVaults(t.Context(), api.ListVaultsRequest{}); !errors.Is(err, boom) {
		t.Errorf("setProgress err = %v, want boom", err)
	}

	// PausedStore.ReadPending error.
	v5, h5, st5, _, _, _, _, _, _, _, _ := newVaultWireRig()
	h5.vaults = []domain.Vault{{ID: "v1", Name: "A"}}
	st5.links["v1"] = vaultlink.Link{RemoteVaultID: "0102"}
	v5.SetDeletions(&fakePausedStore{readErr: boom}, nil)
	if _, err := v5.ListVaults(t.Context(), api.ListVaultsRequest{}); !errors.Is(err, boom) {
		t.Errorf("ReadPending err = %v, want boom", err)
	}
}

func TestVaultList_ResolveDeletions(t *testing.T) {
	t.Parallel()
	vaults, _, _, _, _, _, _, _, _, _, _ := newVaultWireRig()

	// Nil resolver returns ErrNothingPending.
	if _, err := vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "v1", Choice: api.ChoiceKeep}); !errors.Is(err, deletions.ErrNothingPending) {
		t.Errorf("ResolveDeletions nil resolver err = %v, want ErrNothingPending", err)
	}

	paused := &fakePausedStore{
		pending: map[domain.VaultID]*domaintransfer.PausedRemovals{
			"v1": {Direction: domaintransfer.DirectionApply, Files: []domaintransfer.Removal{{Path: "x.md"}}, Tracked: 4},
		},
	}
	hlth := &fakeHealth{}
	resolver := deletions.NewResolveDeletions(deletions.Deps{
		Pending: paused,
		Health:  hlth,
		Clock:   fixedClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
	})
	vaults.SetDeletions(paused, resolver)

	if _, err := vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "v1", Choice: api.ChoiceRemove}); err != nil {
		t.Fatalf("ResolveDeletions: %v", err)
	}
	if !slices.Equal(paused.deleted, []domain.VaultID{"v1"}) || len(hlth.cleared) != 1 {
		t.Errorf("deleted=%v cleared=%v, want [v1] and 1 cleared health item", paused.deleted, hlth.cleared)
	}

	// Second call has nothing pending.
	if _, err := vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "v1", Choice: api.ChoiceRemove}); !errors.Is(err, deletions.ErrNothingPending) {
		t.Errorf("second ResolveDeletions err = %v, want ErrNothingPending", err)
	}
}

func TestRemovals_StopSyncingAndDeleteCloudVault(t *testing.T) {
	t.Parallel()
	vaults, _, st, _, _, _, _, _, _, fg, _ := newVaultWireRig()
	st.links["v1"] = vaultlink.Link{RemoteVaultID: "01020304"}

	if _, err := vaults.StopSyncingVault(t.Context(), api.StopSyncingVaultRequest{VaultID: "v1", DeleteCloudCopy: false}); err != nil {
		t.Fatalf("StopSyncingVault: %v", err)
	}
	if !slices.Equal(fg.forgotten, []domain.VaultID{"v1"}) {
		t.Errorf("forgotten = %v, want [v1]", fg.forgotten)
	}

	if _, err := vaults.StopSyncingVault(t.Context(), api.StopSyncingVaultRequest{VaultID: "missing"}); !errors.Is(err, domainshare.ErrNotConnected) {
		t.Errorf("StopSyncingVault missing err = %v, want ErrNotConnected", err)
	}

	if _, err := vaults.DeleteCloudVault(t.Context(), api.DeleteCloudVaultRequest{RemoteID: "not-valid-hex!"}); !errors.Is(err, catalog.ErrUnknownRemoteVault) {
		t.Errorf("DeleteCloudVault invalid hex err = %v, want ErrUnknownRemoteVault", err)
	}
}

func TestConnections_ListRemoteVaultsConnectAndPreview(t *testing.T) {
	t.Parallel()
	chainBytes, signKey := newTestChain(t)
	remoteID := []byte{0xde, 0xad, 0xbe, 0xef}
	remoteHex := hex.EncodeToString(remoteID)

	bodyBytes, err := (vaultlink.CatalogBody{Name: "Work", Key: make([]byte, 32)}).Encode()
	if err != nil {
		t.Fatal(err)
	}

	h := &fakeHost{
		vaults: []domain.Vault{{ID: "v1", Name: "Work"}},
		files: map[domain.VaultID]*fakeFiles{
			"v1": {
				changes: []host.FileChange{
					{Path: "same.md", Event: host.EventFileAdded, Hash: "h1"},
					{Path: "diff1.md", Event: host.EventFileAdded, Hash: "local-1"},
					{Path: "diff2.md", Event: host.EventFileAdded, Hash: "local-2"},
				},
			},
		},
	}
	st := &fakeState{
		links: map[domain.VaultID]vaultlink.Link{"v1": {RemoteVaultID: remoteHex}},
	}
	cat := &fakeCatalogAccess{
		entries: []*vaultlink.CatalogEntry{{
			Version:         1,
			VaultID:         remoteID,
			IsCreatingVault: true,
			AuthorKey:       signKey,
			Signature:       make([]byte, 64),
			EncryptedBody:   bodyBytes,
		}},
	}
	cl := &fakeCloudVaults{usage: []vaultlink.VaultUsage{{VaultID: remoteID, UsedBytes: 4096}}}
	hd := &fakeHeads{
		heads: map[string][]ports.Head{
			remoteHex: {
				{Path: "same.md", Hash: "h1"},
				{Path: "diff1.md", Hash: "remote-1"},
				{Path: "diff2.md", Hash: "remote-2"},
			},
		},
	}
	idPort := &fakeIdentity{id: sessiondomain.Identity{Chain: chainBytes, DeviceSignKey: signKey}}
	chPort := &fakeChain{chain: chainBytes}

	vaults := New(syncvault.Deps{
		CatalogAccess: cat,
		CatalogFormat: fakeCatalogFormat{},
		Chain:         chPort,
		Crypto:        &fakeCrypto{},
		Identity:      idPort,
		Host:          h,
		State:         st,
		Cloud:         cl,
		Locker:        &fakeLocker{},
		Restore:       syncvault.RestoreDeps{Mirror: fakeMirror{}},
	}, hd)

	// ListRemoteVaults success.
	listed, err := vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{})
	if err != nil {
		t.Fatalf("ListRemoteVaults: %v", err)
	}
	if len(listed.Vaults) != 1 || listed.Vaults[0].RemoteID != remoteHex || listed.Vaults[0].Name != "Work" ||
		!listed.Vaults[0].IsConnected || listed.Vaults[0].SizeBytes != 4096 {
		t.Errorf("ListRemoteVaults = %+v, want 1 connected vault Work with 4096 bytes", listed.Vaults)
	}

	// ListRemoteVaults error.
	cat.err = errors.New("catalog down")
	if _, err := vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{}); err == nil {
		t.Error("ListRemoteVaults with error returned nil, want error")
	}
	cat.err = nil

	// ConnectVault rejects invalid RemoteID before calling connect usecase.
	if _, err := vaults.ConnectVault(t.Context(), api.ConnectVaultRequest{VaultID: "v1", Mode: api.ModeExisting, RemoteID: "zzz"}); !errors.Is(err, catalog.ErrUnknownRemoteVault) {
		t.Errorf("ConnectVault invalid RemoteID err = %v, want ErrUnknownRemoteVault", err)
	}

	// ConnectVault ModeNew, ModeExisting, and unknown mode reach connect usecase.
	idPort.err = sessiondomain.ErrNoIdentity
	if _, err := vaults.ConnectVault(t.Context(), api.ConnectVaultRequest{VaultID: "v1", Mode: api.ModeNew}); !errors.Is(err, sessiondomain.ErrNoIdentity) {
		t.Errorf("ConnectVault ModeNew err = %v, want ErrNoIdentity", err)
	}
	if _, err := vaults.ConnectVault(t.Context(), api.ConnectVaultRequest{VaultID: "v1", Mode: api.ModeExisting, RemoteID: remoteHex}); !errors.Is(err, sessiondomain.ErrNoIdentity) {
		t.Errorf("ConnectVault ModeExisting err = %v, want ErrNoIdentity", err)
	}
	if _, err := vaults.ConnectVault(t.Context(), api.ConnectVaultRequest{VaultID: "v1", Mode: "other"}); err == nil || errors.Is(err, sessiondomain.ErrNoIdentity) {
		t.Errorf("ConnectVault unknown mode err = %v, want unknown mode error", err)
	}
	idPort.err = nil

	// GetConnectPreview rejects invalid RemoteID.
	if _, err := vaults.GetConnectPreview(t.Context(), api.PreviewConnectRequest{VaultID: "v1", RemoteID: "not-hex!"}); !errors.Is(err, catalog.ErrUnknownRemoteVault) {
		t.Errorf("GetConnectPreview invalid RemoteID err = %v, want ErrUnknownRemoteVault", err)
	}

	// GetConnectPreview counts differing notes.
	prev, err := vaults.GetConnectPreview(t.Context(), api.PreviewConnectRequest{VaultID: "v1", RemoteID: remoteHex})
	if err != nil {
		t.Fatalf("GetConnectPreview: %v", err)
	}
	if prev.DifferCount != 2 {
		t.Errorf("DifferCount = %d, want 2", prev.DifferCount)
	}

	// GetConnectPreview propagates heads error.
	hd.err = errors.New("heads error")
	if _, err := vaults.GetConnectPreview(t.Context(), api.PreviewConnectRequest{VaultID: "v1", RemoteID: remoteHex}); err == nil {
		t.Error("GetConnectPreview with heads error returned nil, want error")
	}
}

func TestVaultList_GetStatus(t *testing.T) {
	t.Parallel()
	vaults, h, _, prog, _, _, idPort, chPort, _, _, _ := newVaultWireRig()

	// No identity -> HasIdentity=false, IsReachable=false, no-identity item.
	idPort.err = sessiondomain.ErrNoIdentity
	st, err := vaults.GetStatus(t.Context(), api.GetStatusRequest{})
	if err != nil {
		t.Fatalf("GetStatus no identity: %v", err)
	}
	if st.HasIdentity || st.IsReachable || len(st.Items) != 1 || st.Items[0].Key != keyNoIdentity || st.Items[0].Text != "No identity on this device" {
		t.Errorf("GetStatus no identity = %+v", st)
	}

	// Other identity error propagates.
	boom := errors.New("identity error")
	idPort.err = boom
	if _, err := vaults.GetStatus(t.Context(), api.GetStatusRequest{}); !errors.Is(err, boom) {
		t.Errorf("GetStatus identity error = %v, want boom", err)
	}
	idPort.err = nil

	// Reachable with 0 conflicts -> no items.
	h.vaults = []domain.Vault{{ID: "v1"}, {ID: "v2"}}
	st, err = vaults.GetStatus(t.Context(), api.GetStatusRequest{})
	if err != nil {
		t.Fatalf("GetStatus reachable 0 conflicts: %v", err)
	}
	if !st.HasIdentity || !st.IsReachable || len(st.Items) != 0 {
		t.Errorf("GetStatus reachable 0 conflicts = %+v", st)
	}

	// Unreachable with conflicts summed across vaults (1 + 2 = 3).
	chPort.err = sessiondomain.ErrUnreachable
	prog.statuses["v1"] = ports.Status{ConflictCount: 1}
	prog.statuses["v2"] = ports.Status{ConflictCount: 2}
	st, err = vaults.GetStatus(t.Context(), api.GetStatusRequest{})
	if err != nil {
		t.Fatalf("GetStatus unreachable with conflicts: %v", err)
	}
	if !st.HasIdentity || st.IsReachable || len(st.Items) != 1 || st.Items[0].Key != keyConflicts || st.Items[0].Text != syncvault.GetConflictText(3) {
		t.Errorf("GetStatus unreachable 3 conflicts = %+v", st)
	}

	// Host.GetVaults error in countConflicts.
	h.err = boom
	if _, err := vaults.GetStatus(t.Context(), api.GetStatusRequest{}); !errors.Is(err, boom) {
		t.Errorf("GetStatus GetVaults err = %v, want boom", err)
	}
	h.err = nil

	// Progress.ReadStatus error in countConflicts.
	prog.statusErrs["v2"] = boom
	if _, err := vaults.GetStatus(t.Context(), api.GetStatusRequest{}); !errors.Is(err, boom) {
		t.Errorf("GetStatus ReadStatus err = %v, want boom", err)
	}
}
