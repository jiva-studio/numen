package vaultwire

import (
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
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/syncphase"
	domaintransfer "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog/cataloglog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/contact"
)

type fakeAbsent struct {
	files []host.AbsentFile
	err   error
}

func (f *fakeAbsent) PutAbsentFiles(context.Context, []host.AbsentFile) error { return nil }

func (f *fakeAbsent) CompleteAbsentFiles(context.Context, time.Time) error { return nil }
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

func (l *fakeLocker) LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error) {
	unlock, err := l.LockVault(ctx, id)
	return ctx, unlock, err
}

func (l *fakeLocker) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	return l.LockVault(ctx, id)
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

type fakeChosen struct{}

func (fakeChosen) Execute(context.Context) (bool, error) { return true, nil }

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

type fakeWaker struct {
	passed []domain.VaultID
}

func (w *fakeWaker) PassVault(vault domain.VaultID) { w.passed = append(w.passed, vault) }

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

func (h *fakeHeads) Execute(_ context.Context, remoteID string) ([]ports.Head, error) {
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
	return [32]byte{byte(entry.Version & 0xff)}
}
func (fakeCatalogFormat) GetEntryMessage(*vaultlink.CatalogEntry) []byte { return []byte("msg") }
func (fakeCatalogFormat) EncodeEntry(*vaultlink.CatalogEntry) ([]byte, error) {
	return []byte("encoded"), nil
}
func (fakeCatalogFormat) VerifySignature(_, _, _ []byte) bool { return true }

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

// vaultWireRig is the vault methods over fake ports: the methods and the fakes a test sets up and reads back.
type vaultWireRig struct {
	vaults    *testVaults
	host      *fakeHost
	state     *fakeState
	progress  *fakeProgress
	locker    *fakeLocker
	crypto    *fakeCrypto
	identity  *fakeIdentity
	chain     *fakeChain
	contact   *contact.Contact
	cloud     *fakeCloudVaults
	forgetter *fakeForgetter
	heads     *fakeHeads
	changes   *fakeSubscriptionChanges
}

func newVaultWireRig() vaultWireRig {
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
	catalogs := groups.Catalogs{Log: cataloglog.Deps{Crypto: cr, Identity: id, Chain: ch}, Host: h, Links: st, Locker: lock, Cloud: cl, Forget: fg}
	met := contact.New()
	changes := &fakeSubscriptionChanges{}
	list := groups.VaultList{Host: h, State: st, Statuses: prog, Crypto: cr, Identity: id, Choice: fakeChosen{}, Contact: met, Subscription: changes}
	return vaultWireRig{vaults: newVaults(catalogs, list, hd), host: h, state: st, progress: prog, locker: lock, crypto: cr, identity: id, chain: ch, contact: met,
		cloud: cl, forgetter: fg, heads: hd, changes: changes}
}

func TestVaultList_ResolveDeletions(t *testing.T) {
	t.Parallel()
	vaults := newVaultWireRig().vaults
	wake := &fakeWaker{}
	vaults.SetWaker(wake)

	// Nil resolver returns ErrNothingPending.
	if _, err := vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "v1", Choice: api.ChoiceKeep}); !errors.Is(err, deletions.ErrNothingPending) {
		t.Errorf("ResolveDeletions nil resolver err = %v, want ErrNothingPending", err)
	}

	paused := &fakePausedStore{
		pending: map[domain.VaultID]*domaintransfer.PausedRemovals{
			"v1": {ID: "pause-1", Direction: domaintransfer.DirectionApply, Files: []domaintransfer.Removal{{Path: "x.md"}}, Tracked: 4},
		},
	}
	hlth := &fakeHealth{}
	resolver := deletions.NewResolveDeletions(deletions.Deps{
		Pending: paused,
		Health:  hlth,
		Clock:   fixedClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
	})
	vaults.SetDeletions(paused, resolver)

	if _, err := vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "v1", PauseID: "pause-1", Choice: api.ChoiceRemove}); err != nil {
		t.Fatalf("ResolveDeletions: %v", err)
	}
	if answer := paused.pending["v1"].Answer; answer == nil || answer.Choice != domaintransfer.ChoiceRemove || len(hlth.cleared) != 1 {
		t.Errorf("answer=%+v cleared=%v, want remove kept with the pause and 1 cleared health item", answer, hlth.cleared)
	}
	if !slices.Equal(wake.passed, []domain.VaultID{"v1"}) {
		t.Errorf("passes asked = %v, want one over v1 once the answer is kept", wake.passed)
	}

	// A second answer to the same pause is refused.
	if _, err := vaults.ResolveDeletions(t.Context(), api.ResolveDeletionsRequest{VaultID: "v1", PauseID: "pause-1", Choice: api.ChoiceRemove}); !errors.Is(err, deletions.ErrPauseChanged) {
		t.Errorf("second ResolveDeletions err = %v, want ErrPauseChanged", err)
	}
	if len(wake.passed) != 1 {
		t.Errorf("passes asked = %v, want none for a refused answer or a vault with no pause", wake.passed)
	}
}

func TestRemovals_StopSyncingAndDeleteCloudVault(t *testing.T) {
	t.Parallel()
	rig := newVaultWireRig()
	vaults, st, fg := rig.vaults, rig.state, rig.forgetter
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

	bodyBytes, err := syncformat.NewCatalogBodies().EncodeCatalogBody(vaultlink.CatalogBody{Name: "Work", Key: make([]byte, 32)})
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

	cr, lock := &fakeCrypto{}, &fakeLocker{}
	vaults := newVaults(
		groups.Catalogs{
			Log:  cataloglog.Deps{Catalog: cat, Format: fakeCatalogFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: chPort, Crypto: cr, Identity: idPort, Journals: fakeMirror{}},
			Host: h, Links: st, Cloud: cl, Locker: lock, Health: &fakeHealth{},
		},
		groups.VaultList{Choice: fakeChosen{}, Contact: contact.New(), Crypto: cr, Identity: idPort, Host: h, State: st},
		hd,
	)
	wake := &fakeWaker{}
	vaults.SetWaker(wake)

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
	if len(wake.passed) != 0 {
		t.Errorf("passes asked = %v, want none for a connection that failed", wake.passed)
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

	// ConnectVault ModeExisting links the folder to the vault of the request.
	delete(st.links, "v1")
	if _, err := vaults.ConnectVault(t.Context(), api.ConnectVaultRequest{VaultID: "v1", Mode: api.ModeExisting, RemoteID: remoteHex}); err != nil {
		t.Fatalf("ConnectVault ModeExisting: %v", err)
	}
	if got := st.links["v1"].RemoteVaultID; got != remoteHex {
		t.Errorf("remote vault of the link = %q, want %q", got, remoteHex)
	}
}

func TestVaultList_ListVaultsEncodesTheStateOfTheVault(t *testing.T) {
	t.Parallel()
	rig := newVaultWireRig()
	vaults, h, st, prog := rig.vaults, rig.host, rig.state, rig.progress
	h.vaults = []domain.Vault{{ID: "v-a", Name: "Notes", Path: "/notes"}, {ID: "v-plain", Name: "Local", Path: "/local"}}
	st.links["v-a"] = vaultlink.Link{RemoteVaultID: "0102", SealedKey: []byte("own-key")}
	prog.statuses["v-a"] = ports.Status{LastSyncedAt: time.Date(2026, 3, 15, 14, 30, 0, 0, time.FixedZone("UTC+2", 2*3600)), ConflictCount: 3}
	vaults.SetDeletions(&fakePausedStore{pending: map[domain.VaultID]*domaintransfer.PausedRemovals{
		"v-a": {ID: "pause-1", Direction: domaintransfer.DirectionSend, Files: []domaintransfer.Removal{{Path: "a.md"}, {Path: "b.md"}}, Tracked: 10},
	}}, nil)

	resp, err := vaults.ListVaults(t.Context(), api.ListVaultsRequest{})
	if err != nil {
		t.Fatalf("ListVaults: %v", err)
	}
	if len(resp.Vaults) != 2 {
		t.Fatalf("vaults = %+v, want 2", resp.Vaults)
	}
	plain, linked := resp.Vaults[0], resp.Vaults[1]
	if plain.ID != "v-plain" || plain.State != api.StateNotConnected || plain.Phase != api.SyncPhaseNone || plain.LastSyncedAt != "" || plain.PausedDeletions != nil {
		t.Errorf("plain = %+v, want notConnected with no sync time and no pause", plain)
	}
	if linked.State != api.StateConnected || linked.Phase != api.SyncPhasePaused || linked.RemoteID != "0102" || linked.LastSyncedAt != "2026-03-15T12:30:00Z" || linked.ConflictCount != 3 ||
		linked.PausedDeletions == nil || *linked.PausedDeletions != (api.PausedDeletions{ID: "pause-1", Count: 2, Tracked: 10, Direction: api.DirectionSend}) {
		t.Errorf("linked = %+v, want connected with UTC time, 3 conflicts and the pause 2/10/send", linked)
	}

	boom := errors.New("boom")
	h.err = boom
	if _, err := vaults.ListVaults(t.Context(), api.ListVaultsRequest{}); !errors.Is(err, boom) {
		t.Errorf("ListVaults err = %v, want boom", err)
	}
}

// failedPass is the failure of the last pass over every vault.
type failedPass syncphase.Failure

func (f failedPass) GetFailure(domain.VaultID) syncphase.Failure { return syncphase.Failure(f) }

func TestVaultList_ReadStatusChangeReturnsTheFailureOfAVault(t *testing.T) {
	t.Parallel()
	rig := newVaultWireRig()
	rig.host.vaults = []domain.Vault{{ID: "garden", Name: "Garden"}}
	rig.state.links["garden"] = vaultlink.Link{RemoteVaultID: "0102", SealedKey: []byte("own-key")}
	rig.vaults.SetFailures(failedPass{Text: "health.serverBusyWait", Params: map[string]string{"minutes": "2"}})

	change, err := rig.vaults.ReadStatusChange(t.Context())

	if err != nil || len(change.Vaults) != 1 {
		t.Fatalf("ReadStatusChange = (%+v, %v), want 1 vault", change, err)
	}
	if garden := change.Vaults[0]; garden.Failure != "health.serverBusyWait" || garden.FailureParams["minutes"] != "2" {
		t.Errorf("Garden = %q %v, want the failure of its pass", garden.Failure, garden.FailureParams)
	}
}

func TestVaultList_GetStatusEncodesTheStatusOfTheDevice(t *testing.T) {
	t.Parallel()
	rig := newVaultWireRig()
	vaults, idPort, met := rig.vaults, rig.identity, rig.contact

	idPort.err = sessiondomain.ErrNoIdentity
	st, err := vaults.GetStatus(t.Context(), api.GetStatusRequest{})
	if err != nil {
		t.Fatalf("GetStatus no identity: %v", err)
	}
	if st.HasIdentity || st.IsReachable {
		t.Errorf("GetStatus no identity = %+v", st)
	}

	idPort.err = nil
	st, err = vaults.GetStatus(t.Context(), api.GetStatusRequest{})
	if err != nil {
		t.Fatalf("GetStatus reachable: %v", err)
	}
	if !st.HasIdentity || !st.IsReachable {
		t.Errorf("GetStatus reachable = %+v", st)
	}

	met.Record(sessiondomain.ErrUnreachable)
	st, err = vaults.GetStatus(t.Context(), api.GetStatusRequest{})
	if err != nil {
		t.Fatalf("GetStatus unreachable: %v", err)
	}
	if !st.HasIdentity || st.IsReachable {
		t.Errorf("GetStatus unreachable = %+v", st)
	}

	boom := errors.New("identity error")
	idPort.err = boom
	if _, err := vaults.GetStatus(t.Context(), api.GetStatusRequest{}); !errors.Is(err, boom) {
		t.Errorf("GetStatus identity error = %v, want boom", err)
	}
}

func TestVaultList_ReadStatusChangeListsNoVaultsWithoutIdentity(t *testing.T) {
	t.Parallel()
	rig := newVaultWireRig()
	rig.identity.err = sessiondomain.ErrNoIdentity
	rig.host.err = errors.New("the vaults are not listed without identity")

	change, err := rig.vaults.ReadStatusChange(t.Context())

	if err != nil || change.Status.HasIdentity || change.Phase != api.SyncPhaseNone || len(change.Vaults) != 0 {
		t.Errorf("ReadStatusChange without identity = (%+v, %v), want no identity, no vaults and no error", change, err)
	}
}

// fakeSubscriptionChanges is a count of the changes of the account and of the catalog the server hinted.
type fakeSubscriptionChanges struct{ account, catalog uint64 }

func (c *fakeSubscriptionChanges) CountSubscriptionChanges() uint64 { return c.account }

func (c *fakeSubscriptionChanges) CountCatalogChanges() uint64 { return c.catalog }

func TestVaultList_ReadStatusChangeCarriesTheCountsOfAccountAndCatalogChanges(t *testing.T) {
	t.Parallel()
	rig := newVaultWireRig()
	rig.changes.account, rig.changes.catalog = 4, 2

	change, err := rig.vaults.ReadStatusChange(t.Context())

	if err != nil || change.Status.SubscriptionChanges != 4 || change.Status.CatalogChanges != 2 {
		t.Errorf("ReadStatusChange = (%+v, %v), want 4 changes of the account and 2 of the catalog", change.Status, err)
	}
}

func TestVaultList_ReadStatusChangeNamesTheVaultThatWaitsForItsKey(t *testing.T) {
	t.Parallel()
	rig := newVaultWireRig()
	rig.host.vaults = []domain.Vault{{ID: "groceries", Name: "Groceries"}, {ID: "recipes", Name: "Recipes"}}
	rig.state.links["groceries"] = vaultlink.Link{RemoteVaultID: "0102", SealedKey: []byte("own-key")}
	rig.state.links["recipes"] = vaultlink.Link{RemoteVaultID: "0304", SealedKey: []byte("own-key")}
	rig.progress.statuses["groceries"] = ports.Status{IsKeyPending: true}

	change, err := rig.vaults.ReadStatusChange(t.Context())

	if err != nil || len(change.Vaults) != 2 {
		t.Fatalf("ReadStatusChange = (%+v, %v), want 2 vaults", change, err)
	}
	if change.Vaults[0].Phase != api.SyncPhaseUpdatingKey || change.Vaults[1].Phase != api.SyncPhaseSynced || change.Phase != api.SyncPhaseUpdatingKey {
		t.Errorf("phases = %q, %q and %q for all, want only Groceries and all updating the key", change.Vaults[0].Phase, change.Vaults[1].Phase, change.Phase)
	}
}
