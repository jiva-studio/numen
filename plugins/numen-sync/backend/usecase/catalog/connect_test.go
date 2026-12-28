package catalog

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog/cataloglog"
)

type fakeConnectCatalog struct {
	entries  []*vaultlink.CatalogEntry
	getErr   error
	appended []*vaultlink.CatalogEntry
	appendFn func(entry *vaultlink.CatalogEntry) (bool, error)
}

func (f *fakeConnectCatalog) GetEntries(_ context.Context) ([]*vaultlink.CatalogEntry, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return append([]*vaultlink.CatalogEntry(nil), f.entries...), nil
}

func (f *fakeConnectCatalog) AppendEntry(_ context.Context, entry *vaultlink.CatalogEntry) (bool, error) {
	f.appended = append(f.appended, entry)
	if f.appendFn != nil {
		return f.appendFn(entry)
	}
	f.entries = append(f.entries, entry)
	return true, nil
}

type fakeConnectFormat struct{}

func (fakeConnectFormat) CheckEntry(*vaultlink.CatalogEntry) error { return nil }

func (fakeConnectFormat) GetEntryID(entry *vaultlink.CatalogEntry) [32]byte {
	return sha256.Sum256(append(append([]byte{byte(entry.Version & 0xff)}, entry.VaultID...), entry.EncryptedBody...))
}

func (fakeConnectFormat) GetEntryMessage(entry *vaultlink.CatalogEntry) []byte {
	return append(append([]byte{byte(entry.Version & 0xff)}, entry.VaultID...), entry.EncryptedBody...)
}

func (fakeConnectFormat) EncodeEntry(entry *vaultlink.CatalogEntry) ([]byte, error) {
	return append([]byte{byte(entry.Version & 0xff)}, entry.VaultID...), nil
}

func (fakeConnectFormat) VerifySignature(_, _, _ []byte) bool { return true }

type fakeConnectChain struct {
	chain []byte
	err   error
}

func (f *fakeConnectChain) GetAccountChain(_ context.Context) ([]byte, error) { return f.chain, f.err }
func (f *fakeConnectChain) SendAccountChain(_ context.Context) error          { return nil }

type fakeConnectCrypto struct {
	sealFn func(dataContext, plain []byte) ([]byte, error)
	openFn func(dataContext, sealed []byte) ([]byte, error)
}

func (f *fakeConnectCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	if f.sealFn != nil {
		return f.sealFn(dataContext, plain)
	}
	return append([]byte("sealed:"), plain...), nil
}

func (f *fakeConnectCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	if f.openFn != nil {
		return f.openFn(dataContext, sealed)
	}
	return bytes.TrimPrefix(sealed, []byte("sealed:")), nil
}

type fakeConnectIdentity struct {
	public session.Identity
	pubErr error
	signFn func(msg []byte) ([]byte, error)
}

func (f *fakeConnectIdentity) GetPublicIdentity(_ context.Context) (session.Identity, error) {
	return f.public, f.pubErr
}

func (f *fakeConnectIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	if f.signFn != nil {
		return f.signFn(message)
	}
	return bytes.Repeat([]byte{0x5a}, 64), nil
}

type fakeConnectHost struct {
	vaults  []domain.Vault
	listErr error
	listFn  func(call int) ([]domain.Vault, error)
	calls   int
}

func (f *fakeConnectHost) GetVaults(_ context.Context) ([]domain.Vault, error) {
	f.calls++
	if f.listFn != nil {
		return f.listFn(f.calls)
	}
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]domain.Vault(nil), f.vaults...), nil
}

func (f *fakeConnectHost) GetFiles(domain.VaultID) ports.Files         { return nil }
func (f *fakeConnectHost) GetAbsent(domain.VaultID) ports.Absent       { return nil }
func (f *fakeConnectHost) GetTransfers(domain.VaultID) ports.Transfers { return nil }
func (f *fakeConnectHost) Store(domain.VaultID) ports.Store            { return nil }

type fakeConnectLinks struct {
	links       map[domain.VaultID]vaultlink.Link
	readErrs    map[domain.VaultID]error
	readFn      func(call int, id domain.VaultID) (vaultlink.Link, error)
	writeErr    error
	readCount   int
	savedVault  domain.VaultID
	savedLink   vaultlink.Link
	writeCalled bool
}

func newFakeConnectLinks() *fakeConnectLinks {
	return &fakeConnectLinks{
		links:    map[domain.VaultID]vaultlink.Link{},
		readErrs: map[domain.VaultID]error{},
	}
}

func (f *fakeConnectLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	f.readCount++
	if f.readFn != nil {
		return f.readFn(f.readCount, id)
	}
	if err, isSet := f.readErrs[id]; isSet {
		return vaultlink.Link{}, err
	}
	link, isFound := f.links[id]
	if !isFound {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (f *fakeConnectLinks) WriteLink(_ context.Context, id domain.VaultID, link vaultlink.Link) error {
	f.writeCalled = true
	f.savedVault = id
	f.savedLink = link
	if f.writeErr != nil {
		return f.writeErr
	}
	f.links[id] = link
	return nil
}

func (f *fakeConnectLinks) UpdateLink(_ context.Context, _ domain.VaultID, _ func(*vaultlink.Link) error) error {
	return nil
}

type fakeConnectJournals struct {
	journals map[restore.Kind]restore.Journal
}

func (f *fakeConnectJournals) ReadJournal(_ context.Context, kind restore.Kind) (restore.Journal, error) {
	return f.journals[kind], nil
}

func (f *fakeConnectJournals) WriteJournal(_ context.Context, journal restore.Journal) error {
	f.journals[journal.Kind] = journal
	return nil
}

type fakeConnectForgetter struct {
	forgotten []domain.VaultID
	err       error
}

func (f *fakeConnectForgetter) ForgetVault(_ context.Context, id domain.VaultID) error {
	f.forgotten = append(f.forgotten, id)
	return f.err
}

type fakeConnectHealth struct {
	cleared  []string
	clearErr error
}

func (f *fakeConnectHealth) Report(_ context.Context, _ health.Item) error { return nil }

func (f *fakeConnectHealth) Clear(_ context.Context, key string) error {
	f.cleared = append(f.cleared, key)
	return f.clearErr
}

type fakeConnectLocker struct {
	lockErr   error
	lockedIDs []domain.VaultID
	unlocked  int
}

func (f *fakeConnectLocker) LockVault(_ context.Context, id domain.VaultID) (func(), error) {
	f.lockedIDs = append(f.lockedIDs, id)
	if f.lockErr != nil {
		return nil, f.lockErr
	}
	return func() { f.unlocked++ }, nil
}

func (f *fakeConnectLocker) LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error) {
	unlock, err := f.LockVault(ctx, id)
	return ctx, unlock, err
}

func (f *fakeConnectLocker) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	return f.LockVault(ctx, id)
}

func (f *fakeConnectLocker) IsLocked(domain.VaultID) bool { return false }

type seqByteReader struct {
	next      byte
	remaining int
	limited   bool
}

func (r *seqByteReader) Read(p []byte) (int, error) {
	if r.limited && r.remaining <= 0 {
		return 0, io.ErrUnexpectedEOF
	}
	n := len(p)
	if r.limited && n > r.remaining {
		n = r.remaining
	}
	for i := range n {
		p[i] = r.next
		r.next++
	}
	if r.limited {
		r.remaining -= n
	}
	if r.limited && n < len(p) {
		return n, io.ErrUnexpectedEOF
	}
	return n, nil
}

type connectFixture struct {
	catalog  *fakeConnectCatalog
	chain    *fakeConnectChain
	crypto   *fakeConnectCrypto
	identity *fakeConnectIdentity
	host     *fakeConnectHost
	links    *fakeConnectLinks
	forget   *fakeConnectForgetter
	health   *fakeConnectHealth
	locker   *fakeConnectLocker
	random   *seqByteReader
	uc       *ConnectVault
}

func makeConnectTestChain(t *testing.T) ([]byte, []byte) {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(recovery, device.Public(), "Test", time.Unix(1_700_000_100, 0))
	if err != nil {
		t.Fatal(err)
	}
	return chain.Bytes(), device.Public().Sign
}

func newConnectFixture(t *testing.T) *connectFixture {
	t.Helper()
	chainBytes, signKey := makeConnectTestChain(t)
	f := &connectFixture{
		catalog:  &fakeConnectCatalog{},
		chain:    &fakeConnectChain{chain: chainBytes},
		crypto:   &fakeConnectCrypto{},
		identity: &fakeConnectIdentity{public: session.Identity{DeviceSignKey: signKey, Chain: chainBytes}},
		host: &fakeConnectHost{vaults: []domain.Vault{
			{ID: "v1", Name: "Notes", Path: "/vaults/notes"},
			{ID: "v2", Name: "Work", Path: "/vaults/work"},
		}},
		links:  newFakeConnectLinks(),
		forget: &fakeConnectForgetter{},
		health: &fakeConnectHealth{},
		locker: &fakeConnectLocker{},
		random: &seqByteReader{next: 1},
	}
	f.uc = NewConnectVault(Deps{
		Log: cataloglog.NewLog(cataloglog.Deps{
			Catalog: f.catalog, Format: fakeConnectFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: f.chain, Crypto: f.crypto, Identity: f.identity,
			Journals: &fakeConnectJournals{journals: map[restore.Kind]restore.Journal{}},
		}),
		Crypto:   f.crypto,
		Identity: f.identity,
		Host:     f.host,
		State:    f.links,
		Forget:   f.forget,
		Health:   f.health,
		Random:   f.random,
		Locker:   f.locker,
	})
	return f
}

func (f *connectFixture) addCatalogVault(t *testing.T, remoteID []byte, name string, removed bool) {
	t.Helper()
	f.addCatalogBody(t, remoteID, vaultlink.CatalogBody{
		LocalID: "origin",
		Name:    name,
		Key:     bytes.Repeat([]byte{0x33}, keySize),
		Removed: removed,
	})
}

func (f *connectFixture) addCatalogBody(t *testing.T, remoteID []byte, body vaultlink.CatalogBody) {
	t.Helper()
	plain, err := syncformat.NewCatalogBodies().EncodeCatalogBody(body)
	if err != nil {
		t.Fatal(err)
	}
	entry := &vaultlink.CatalogEntry{
		Version:         uint64(len(f.catalog.entries)) + 1,
		VaultID:         remoteID,
		IsCreatingVault: true,
		AuthorKey:       f.identity.public.DeviceSignKey,
		Signature:       bytes.Repeat([]byte{0x5a}, 64),
		EncryptedBody:   append([]byte("sealed:"), plain...),
	}
	if n := len(f.catalog.entries); n > 0 {
		prev := fakeConnectFormat{}.GetEntryID(f.catalog.entries[n-1])
		entry.PrevHash = prev[:]
	}
	f.catalog.entries = append(f.catalog.entries, entry)
}

func TestConnectVaultExecuteLocking(t *testing.T) {
	t.Run("returns lock error without running connect", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("lock failed")
		f.locker.lockErr = wantErr

		err := f.uc.Execute(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
		if f.locker.unlocked != 0 {
			t.Fatalf("unlocked = %d, want 0", f.locker.unlocked)
		}
	})

	t.Run("locks and unlocks on both success and failure", func(t *testing.T) {
		f := newConnectFixture(t)
		if err := f.uc.Execute(t.Context(), ConnectInput{VaultID: "v1", Mode: Mode(99)}); !errors.Is(err, errUnknownMode) {
			t.Fatalf("Execute() err = %v, want errUnknownMode", err)
		}
		if f.locker.unlocked != 1 {
			t.Fatalf("unlocked after error = %d, want 1", f.locker.unlocked)
		}

		if err := f.uc.Execute(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew}); err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if f.locker.unlocked != 2 {
			t.Fatalf("unlocked after success = %d, want 2", f.locker.unlocked)
		}
	})
}

func TestConnectVaultModeNewSuccess(t *testing.T) {
	f := newConnectFixture(t)

	err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
	if err != nil {
		t.Fatalf("ExecuteHeld() err = %v", err)
	}
	if len(f.catalog.appended) != 1 {
		t.Fatalf("len(appended) = %d, want 1", len(f.catalog.appended))
	}
	entry := f.catalog.appended[0]
	if !entry.IsCreatingVault || len(entry.VaultID) != 16 {
		t.Fatalf("entry = %+v, want creating entry with 16-byte VaultID", entry)
	}
	if !f.links.writeCalled || f.links.savedVault != "v1" {
		t.Fatalf("WriteLink not called for v1")
	}
	wantRemote := hex.EncodeToString(entry.VaultID)
	if f.links.savedLink.RemoteVaultID != wantRemote || f.links.savedLink.CatalogName != "Notes" {
		t.Fatalf("saved link = %+v, want remote=%s name=Notes", f.links.savedLink, wantRemote)
	}
	if len(f.links.savedLink.SealedKey) == 0 {
		t.Fatalf("saved link SealedKey is empty")
	}
	wantHealthKey := healthkey.Create(keyOtherIdentity, "v1")
	if len(f.health.cleared) != 1 || f.health.cleared[0] != wantHealthKey {
		t.Fatalf("cleared health keys = %v, want [%s]", f.health.cleared, wantHealthKey)
	}
}

func TestConnectVaultModeExistingSuccessAndErrors(t *testing.T) {
	remoteID := bytes.Repeat([]byte{0xab}, 16)
	remoteHex := hex.EncodeToString(remoteID)

	t.Run("connects to existing non-removed remote vault", func(t *testing.T) {
		f := newConnectFixture(t)
		f.addCatalogVault(t, remoteID, "Cloud Notes", false)

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeExisting, RemoteID: remoteHex})
		if err != nil {
			t.Fatalf("ExecuteHeld() err = %v", err)
		}
		if !f.links.writeCalled || f.links.savedLink.RemoteVaultID != remoteHex || f.links.savedLink.CatalogName != "Notes" {
			t.Fatalf("saved link = %+v", f.links.savedLink)
		}
		if want := append([]byte("sealed:"), bytes.Repeat([]byte{0x33}, keySize)...); !bytes.Equal(f.links.savedLink.SealedKey, want) {
			t.Errorf("sealed key = %q, want the sealed key of the vault in the catalog", f.links.savedLink.SealedKey)
		}
	})

	t.Run("keeps the key of each epoch of the vault", func(t *testing.T) {
		f := newConnectFixture(t)
		first, second := bytes.Repeat([]byte{0x11}, keySize), bytes.Repeat([]byte{0x22}, keySize)
		f.addCatalogBody(t, remoteID, vaultlink.CatalogBody{LocalID: "remote", Name: "Cloud Notes", Key: first, Keys: []vaultlink.VaultKey{{Epoch: 0, Key: first}, {Epoch: 1, Key: second}}})

		if err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeExisting, RemoteID: remoteHex}); err != nil {
			t.Fatalf("ExecuteHeld() err = %v", err)
		}
		if later := f.links.savedLink.LaterKeys; len(later) != 1 || later[0].Epoch != 1 {
			t.Errorf("later keys = %+v, want the key of epoch 1", later)
		}
	})

	t.Run("rejects invalid hex remote ID", func(t *testing.T) {
		f := newConnectFixture(t)
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeExisting, RemoteID: "not-hex"})
		if !errors.Is(err, ErrUnknownRemoteVault) {
			t.Fatalf("err = %v, want ErrUnknownRemoteVault", err)
		}
	})

	t.Run("rejects removed remote vault", func(t *testing.T) {
		f := newConnectFixture(t)
		f.addCatalogVault(t, remoteID, "Deleted", true)

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeExisting, RemoteID: remoteHex})
		if !errors.Is(err, ErrUnknownRemoteVault) {
			t.Fatalf("err = %v, want ErrUnknownRemoteVault", err)
		}
	})

	t.Run("rejects absent remote vault", func(t *testing.T) {
		f := newConnectFixture(t)
		f.addCatalogVault(t, bytes.Repeat([]byte{0xcd}, 16), "Other", false)

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeExisting, RemoteID: remoteHex})
		if !errors.Is(err, ErrUnknownRemoteVault) {
			t.Fatalf("err = %v, want ErrUnknownRemoteVault", err)
		}
		if f.links.writeCalled {
			t.Error("a link was written for a vault the catalog does not list")
		}
	})

	t.Run("propagates catalog read and merge errors", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("catalog down")
		f.catalog.getErr = wantErr
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeExisting, RemoteID: remoteHex})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}

		f2 := newConnectFixture(t)
		f2.addCatalogVault(t, remoteID, "Cloud Notes", false)
		openErr := errors.New("decrypt failed")
		f2.crypto.openFn = func(_, _ []byte) ([]byte, error) { return nil, openErr }
		err = f2.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeExisting, RemoteID: remoteHex})
		if !errors.Is(err, openErr) {
			t.Fatalf("err = %v, want %v", err, openErr)
		}
	})
}

func TestConnectVault_AppendsAfterTheEntryOfADeviceThatAppendedFirst(t *testing.T) {
	f := newConnectFixture(t)
	f.catalog.appendFn = func(*vaultlink.CatalogEntry) (bool, error) {
		if len(f.catalog.appended) > 1 {
			return true, nil
		}
		f.addCatalogVault(t, bytes.Repeat([]byte{0xcd}, 16), "Other", false)
		return false, nil
	}

	if err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew}); err != nil {
		t.Fatal(err)
	}

	if len(f.catalog.appended) != 2 {
		t.Fatalf("append attempts = %d, want 2", len(f.catalog.appended))
	}
	previous := fakeConnectFormat{}.GetEntryID(f.catalog.entries[0])
	if last := f.catalog.appended[1]; last.Version != 2 || !bytes.Equal(last.PrevHash, previous[:]) {
		t.Errorf("second attempt = version %d after %x, want version 2 after the entry of the other device", last.Version, last.PrevHash)
	}
}

func TestConnectVault_FailsAfterThreeLostRacesAndWritesNoLink(t *testing.T) {
	f := newConnectFixture(t)
	rival := byte(0)
	f.catalog.appendFn = func(*vaultlink.CatalogEntry) (bool, error) {
		rival++
		f.addCatalogVault(t, bytes.Repeat([]byte{rival}, 16), "Other", false)
		return false, nil
	}

	err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})

	if !errors.Is(err, ErrCatalogBusy) {
		t.Errorf("err = %v, want ErrCatalogBusy", err)
	}
	if len(f.catalog.appended) != 3 {
		t.Errorf("append attempts = %d, want 3", len(f.catalog.appended))
	}
	if f.links.writeCalled {
		t.Error("a link was written without an entry in the catalog")
	}
}

func TestConnectVault_ConnectsOnlyOneFolderToAVaultWhenTwoRequestsRace(t *testing.T) {
	f := newConnectFixture(t)
	remoteID := bytes.Repeat([]byte{0xab}, 16)
	f.addCatalogVault(t, remoteID, "Cloud Notes", false)
	var arrived atomic.Int32
	bothArrived := make(chan struct{})
	f.host.listFn = func(int) ([]domain.Vault, error) {
		if arrived.Add(1) == 2 {
			close(bothArrived)
		}
		select {
		case <-bothArrived:
		case <-time.After(100 * time.Millisecond):
		}
		return f.host.vaults, nil
	}
	errs := make(chan error, 2)
	for _, id := range []domain.VaultID{"v1", "v2"} {
		go func() {
			errs <- f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: id, Mode: ModeExisting, RemoteID: hex.EncodeToString(remoteID)})
		}()
	}

	first, second := <-errs, <-errs

	if (first == nil) == (second == nil) || !errors.Is(errors.Join(first, second), ErrCopyOfConnectedVault) {
		t.Errorf("results = %v and %v, want one connected and ErrCopyOfConnectedVault for the other", first, second)
	}
	if len(f.links.links) != 1 {
		t.Errorf("%d folders are connected to the vault, want 1", len(f.links.links))
	}
}

func TestConnectVaultValidationAndPreconditions(t *testing.T) {
	t.Run("unknown mode", func(t *testing.T) {
		f := newConnectFixture(t)
		if err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: 0}); !errors.Is(err, errUnknownMode) {
			t.Fatalf("err = %v, want errUnknownMode", err)
		}
	})

	t.Run("identity error", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("no identity")
		f.identity.pubErr = wantErr
		if err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew}); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if f.links.readCount != 0 {
			t.Errorf("%d links were read without an identity, want none", f.links.readCount)
		}
	})

	t.Run("rejects received share vault", func(t *testing.T) {
		f := newConnectFixture(t)
		f.links.links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, share.ErrReceivedNotSynced) {
			t.Fatalf("err = %v, want ErrReceivedNotSynced", err)
		}
	})

	t.Run("propagates ReadLink error in checkNotReceived", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("link corrupt")
		f.links.readErrs["v1"] = wantErr
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("rejects copy of another vault connected to same remote ID", func(t *testing.T) {
		f := newConnectFixture(t)
		remoteHex := hex.EncodeToString(bytes.Repeat([]byte{0x11}, 16))
		f.links.links["v2"] = vaultlink.Link{RemoteVaultID: remoteHex}

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeExisting, RemoteID: remoteHex})
		if !errors.Is(err, ErrCopyOfConnectedVault) {
			t.Fatalf("err = %v, want ErrCopyOfConnectedVault", err)
		}
	})

	t.Run("rejects copy when own link matches another vault remote ID", func(t *testing.T) {
		f := newConnectFixture(t)
		remoteHex := hex.EncodeToString(bytes.Repeat([]byte{0x22}, 16))
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: remoteHex, SealedKey: append([]byte("sealed:"), bytes.Repeat([]byte{1}, 32)...)}
		f.links.links["v2"] = vaultlink.Link{RemoteVaultID: remoteHex}

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, ErrCopyOfConnectedVault) {
			t.Fatalf("err = %v, want ErrCopyOfConnectedVault", err)
		}
	})

	t.Run("rejects vault already connected to own identity", func(t *testing.T) {
		f := newConnectFixture(t)
		remoteHex := hex.EncodeToString(bytes.Repeat([]byte{0x44}, 16))
		f.links.links["v1"] = vaultlink.Link{
			RemoteVaultID: remoteHex,
			SealedKey:     append([]byte("sealed:"), bytes.Repeat([]byte{7}, 32)...),
		}

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, errAlreadyConnected) {
			t.Fatalf("err = %v, want errAlreadyConnected", err)
		}
	})

	t.Run("propagates non-foreign OpenData error in checkNotConnected", func(t *testing.T) {
		f := newConnectFixture(t)
		remoteHex := hex.EncodeToString(bytes.Repeat([]byte{0x44}, 16))
		f.links.links["v1"] = vaultlink.Link{
			RemoteVaultID: remoteHex,
			SealedKey:     []byte("sealed:abc"),
		}
		wantErr := errors.New("crypto failure")
		f.crypto.openFn = func(_, _ []byte) ([]byte, error) { return nil, wantErr }

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("forgets foreign identity link before reconnecting", func(t *testing.T) {
		f := newConnectFixture(t)
		remoteHex := hex.EncodeToString(bytes.Repeat([]byte{0x55}, 16))
		f.links.links["v1"] = vaultlink.Link{
			RemoteVaultID: remoteHex,
			SealedKey:     []byte("foreign"),
		}
		f.crypto.openFn = func(_, _ []byte) ([]byte, error) { return nil, session.ErrCannotOpen }

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if err != nil {
			t.Fatalf("ExecuteHeld() err = %v", err)
		}
		if len(f.forget.forgotten) != 1 || f.forget.forgotten[0] != "v1" {
			t.Fatalf("forgotten = %v, want [v1]", f.forget.forgotten)
		}
	})

	t.Run("propagates ForgetVault error for foreign key", func(t *testing.T) {
		f := newConnectFixture(t)
		remoteHex := hex.EncodeToString(bytes.Repeat([]byte{0x55}, 16))
		f.links.links["v1"] = vaultlink.Link{
			RemoteVaultID: remoteHex,
			SealedKey:     []byte("foreign"),
		}
		f.crypto.openFn = func(_, _ []byte) ([]byte, error) { return nil, session.ErrCannotOpen }
		wantErr := errors.New("forget failed")
		f.forget.err = wantErr

		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("vault missing from host list returns error", func(t *testing.T) {
		f := newConnectFixture(t)
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "unknown-vault", Mode: ModeNew})
		if err == nil || !strings.Contains(err.Error(), "unknown-vault") {
			t.Fatalf("err = %v, want error naming unknown-vault", err)
		}
	})

	t.Run("propagates Host.GetVaults error in getVault", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("host list failed")
		f.host.listFn = func(call int) ([]domain.Vault, error) {
			if call == 1 {
				return f.host.vaults, nil
			}
			return nil, wantErr
		}
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestConnectVaultForgetOtherServer(t *testing.T) {
	t.Run("ErrOtherServer calls ForgetVault", func(t *testing.T) {
		f := newConnectFixture(t)
		f.links.readErrs["v1"] = vaultlink.ErrOtherServer
		if err := f.uc.forgetOtherServer(t.Context(), "v1"); err != nil {
			t.Fatalf("forgetOtherServer() err = %v", err)
		}
		if len(f.forget.forgotten) != 1 || f.forget.forgotten[0] != "v1" {
			t.Fatalf("forgotten = %v, want [v1]", f.forget.forgotten)
		}
	})

	t.Run("ErrNotConnected returns nil without forgetting", func(t *testing.T) {
		f := newConnectFixture(t)
		if err := f.uc.forgetOtherServer(t.Context(), "v1"); err != nil {
			t.Fatalf("forgetOtherServer() err = %v", err)
		}
		if len(f.forget.forgotten) != 0 {
			t.Fatalf("forgotten = %v, want empty", f.forget.forgotten)
		}
	})

	t.Run("other error is returned", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("io error")
		f.links.readErrs["v1"] = wantErr
		if err := f.uc.forgetOtherServer(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("forgetOtherServer() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("ExecuteHeld propagates forgetOtherServer error", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("forget failed")
		f.forget.err = wantErr
		f.links.readFn = func(call int, id domain.VaultID) (vaultlink.Link, error) {
			if id == "v1" && call >= 4 {
				return vaultlink.Link{}, vaultlink.ErrOtherServer
			}
			return vaultlink.Link{}, vaultlink.ErrNotConnected
		}
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("ExecuteHeld() err = %v, want %v", err, wantErr)
		}
	})
}

func TestConnectVaultWriteAndRandomErrors(t *testing.T) {
	t.Run("random error on key generation", func(t *testing.T) {
		f := newConnectFixture(t)
		f.random.limited = true
		f.random.remaining = 10
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
		}
	})

	t.Run("random error on remote ID generation", func(t *testing.T) {
		f := newConnectFixture(t)
		f.random.limited = true
		f.random.remaining = keySize
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("err = %v, want io.ErrUnexpectedEOF", err)
		}
	})

	t.Run("appendEntry error", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("append failed")
		f.catalog.appendFn = func(*vaultlink.CatalogEntry) (bool, error) { return false, wantErr }
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("SealKeys error prevents WriteLink", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("seal key failed")
		calls := 0
		f.crypto.sealFn = func(_, plain []byte) ([]byte, error) {
			calls++
			if calls == 2 {
				return nil, wantErr
			}
			return append([]byte("sealed:"), plain...), nil
		}
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if f.links.writeCalled {
			t.Fatalf("WriteLink should not be called after SealKeys error")
		}
	})

	t.Run("ErrNotExist maps to FolderMissingError", func(t *testing.T) {
		f := newConnectFixture(t)
		f.links.writeErr = host.ErrNotExist
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		missing, isMissing := errors.AsType[vaultlink.FolderMissingError](err)
		if !isMissing {
			t.Fatalf("err = %v, want FolderMissingError", err)
		}
		if missing.Name != "Notes" || missing.Path != "/vaults/notes" {
			t.Fatalf("FolderMissingError = %+v, want Notes /vaults/notes", missing)
		}
	})

	t.Run("ErrNoVaults maps to FolderMissingError", func(t *testing.T) {
		f := newConnectFixture(t)
		f.links.writeErr = vaultlink.ErrNoVaults
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		missing, isMissing := errors.AsType[vaultlink.FolderMissingError](err)
		if !isMissing {
			t.Fatalf("err = %v, want FolderMissingError", err)
		}
		if missing.Name != "Notes" || missing.Path != "/vaults/notes" {
			t.Fatalf("FolderMissingError = %+v, want Notes /vaults/notes", missing)
		}
	})

	t.Run("Health.Clear error is returned", func(t *testing.T) {
		f := newConnectFixture(t)
		wantErr := errors.New("clear failed")
		f.health.clearErr = wantErr
		err := f.uc.ExecuteHeld(t.Context(), ConnectInput{VaultID: "v1", Mode: ModeNew})
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}
