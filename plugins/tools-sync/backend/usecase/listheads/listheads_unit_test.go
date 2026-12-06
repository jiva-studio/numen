package listheads

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog/cataloglog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/serverheads"
)

type stubIdentity struct {
	ports.Identity
	id  session.Identity
	err error
}

func (s *stubIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return s.id, s.err
}

type stubChain struct {
	ports.Chain
	chain []byte
	err   error
}

func (s *stubChain) GetAccountChain(context.Context) ([]byte, error) {
	return s.chain, s.err
}

type stubCatalog struct {
	ports.CatalogAccess
	entries []*vaultlink.CatalogEntry
	err     error
}

func (s *stubCatalog) GetEntries(context.Context) ([]*vaultlink.CatalogEntry, error) {
	return s.entries, s.err
}

type stubCrypto struct {
	ports.Crypto
	plain       []byte
	err         error
	lastContext []byte
	lastSealed  []byte
}

func (s *stubCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	s.lastContext = append([]byte(nil), dataContext...)
	s.lastSealed = append([]byte(nil), sealed...)
	if s.err != nil {
		return nil, s.err
	}
	return s.plain, nil
}

type stubJournals struct{ ports.Journals }

func (stubJournals) ReadJournal(context.Context, restore.Kind) (restore.Journal, error) {
	return restore.Journal{}, nil
}

func (stubJournals) WriteJournal(context.Context, restore.Journal) error { return nil }

// portDeps are the ports the real use cases of the catalog and of the restore read through.
type portDeps struct {
	Catalog        ports.CatalogAccess
	Journals       ports.Journals
	Chain          ports.Chain
	Revisions      ports.RevisionReader
	Crypto         ports.Crypto
	Identity       ports.Identity
	CatalogFormat  vaultlink.CatalogFormat
	RevisionFormat note.RevisionFormat
}

func build(deps portDeps) *ListHeads {
	return NewListHeads(Deps{
		Keys: catalog.NewListVaultKeys(catalog.Deps{
			Log: cataloglog.NewLog(cataloglog.Deps{
				Catalog: deps.Catalog, Format: deps.CatalogFormat, Bodies: syncformat.NewCatalogBodies(), Chain: deps.Chain, Crypto: deps.Crypto,
				Identity: deps.Identity, Journals: deps.Journals,
			}),
			Crypto: deps.Crypto, Identity: deps.Identity,
		}),
		Heads: serverheads.NewListVaultHeads(serverheads.Deps{
			Identity: deps.Identity, Chain: deps.Chain, Revisions: deps.Revisions, RevisionFormat: deps.RevisionFormat, Metas: syncformat.New(),
		}),
	})
}

type pageCall struct {
	vaultID []byte
	since   uint64
	limit   uint32
}

type stubRevisions struct {
	pages []note.RevisionPage
	errs  []error
	calls []pageCall
}

func (s *stubRevisions) GetPage(_ context.Context, vaultID []byte, since uint64, limit uint32) (note.RevisionPage, error) {
	idx := len(s.calls)
	s.calls = append(s.calls, pageCall{vaultID: append([]byte(nil), vaultID...), since: since, limit: limit})
	if idx < len(s.errs) && s.errs[idx] != nil {
		return note.RevisionPage{}, s.errs[idx]
	}
	if idx < len(s.pages) {
		return s.pages[idx], nil
	}
	return note.RevisionPage{}, nil
}

type stubCatalogFormat struct {
	checkErr error
	validSig []byte
}

func (f stubCatalogFormat) CheckEntry(entry *vaultlink.CatalogEntry) error {
	if f.checkErr != nil {
		return f.checkErr
	}
	if entry == nil {
		return errors.New("nil entry")
	}
	return nil
}

func (stubCatalogFormat) GetEntryID(entry *vaultlink.CatalogEntry) [32]byte {
	var id [32]byte
	if entry != nil {
		id[0] = byte(entry.Version & 0xff)
	}
	return id
}

func (stubCatalogFormat) GetEntryMessage(entry *vaultlink.CatalogEntry) []byte {
	if entry == nil {
		return nil
	}
	return []byte{byte(entry.Version & 0xff)}
}

func (stubCatalogFormat) EncodeEntry(*vaultlink.CatalogEntry) ([]byte, error) { return nil, nil }

func (f stubCatalogFormat) VerifySignature(_, signature, _ []byte) bool {
	return bytes.Equal(signature, f.validSig)
}

type stubRevisionFormat struct {
	validSig []byte
}

func (stubRevisionFormat) CheckRevision(rev *note.Revision) error {
	if rev == nil {
		return errors.New("nil revision")
	}
	return nil
}

func (stubRevisionFormat) GetRevisionID(rev *note.Revision) [32]byte {
	var id [32]byte
	if rev != nil {
		id[0] = byte(rev.FileVersion & 0xff)
		if len(rev.FileID) > 0 {
			id[1] = rev.FileID[0]
		}
	}
	return id
}

func (stubRevisionFormat) GetRevisionMessage(rev *note.Revision) []byte {
	if rev == nil {
		return nil
	}
	return []byte{byte(rev.FileVersion & 0xff)}
}

func (stubRevisionFormat) CheckPage(int, uint64, uint64, bool) error { return nil }

func (f stubRevisionFormat) VerifySignature(_, signature, _ []byte) bool {
	return bytes.Equal(signature, f.validSig)
}

func createTestChain(t *testing.T) ([]byte, []byte) {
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
	chain, err = chain.AppendDevice(recovery, device.Public(), "Laptop", time.Unix(1_700_000_100, 0))
	if err != nil {
		t.Fatal(err)
	}
	return chain.Bytes(), device.Public().Sign
}

func createLiveStoredRevision(
	t *testing.T,
	vaultID []byte,
	fileID []byte,
	authorKey []byte,
	validSig []byte,
	vaultKey [32]byte,
	epoch uint32,
	version uint64,
	path string,
	hash string,
) *note.StoredRevision {
	t.Helper()
	metaKey := bytes.Repeat([]byte{0x42}, 32)
	sealed, err := syncformat.New().SealVaultMeta(rand.Reader, vaultKey, vaultID, fileID, note.Meta{
		Path: path,
		Size: 12,
		Hash: hash,
		Key:  metaKey,
		Kind: note.KindMarkdown,
	})
	if err != nil {
		t.Fatal(err)
	}
	rev := &note.Revision{
		VaultID:       vaultID,
		FileID:        fileID,
		EncryptedMeta: sealed,
		Epoch:         epoch,
		AuthorKey:     authorKey,
		Signature:     validSig,
		FileVersion:   version,
	}
	revID := stubRevisionFormat{validSig: validSig}.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: revID[:], Seq: version}
}

// baseDeps is the ports over a catalog with one entry: the ports, the key the entry is signed with, its signature,
// and the stubs a test reads back.
type baseDeps struct {
	deps          portDeps
	deviceSignKey []byte
	validSig      []byte
	crypto        *stubCrypto
	revs          *stubRevisions
}

func createBaseDeps(t *testing.T, vaultID []byte, body vaultlink.CatalogBody) baseDeps {
	t.Helper()
	chainBytes, deviceSignKey := createTestChain(t)
	validSig := bytes.Repeat([]byte{0x11}, 64)
	bodyBytes, err := syncformat.NewCatalogBodies().EncodeCatalogBody(body)
	if err != nil {
		t.Fatal(err)
	}
	crypto := &stubCrypto{plain: bodyBytes}
	revs := &stubRevisions{}
	entry := &vaultlink.CatalogEntry{
		Version:         1,
		VaultID:         vaultID,
		IsCreatingVault: true,
		AuthorKey:       deviceSignKey,
		Signature:       validSig,
		EncryptedBody:   []byte("sealed-body-v1"),
	}
	deps := portDeps{
		Catalog:        &stubCatalog{entries: []*vaultlink.CatalogEntry{entry}},
		Journals:       stubJournals{},
		Chain:          &stubChain{chain: chainBytes},
		Revisions:      revs,
		Crypto:         crypto,
		Identity:       &stubIdentity{id: session.Identity{Chain: chainBytes, DeviceSignKey: deviceSignKey}},
		CatalogFormat:  stubCatalogFormat{validSig: validSig},
		RevisionFormat: stubRevisionFormat{validSig: validSig},
	}
	return baseDeps{deps: deps, deviceSignKey: deviceSignKey, validSig: validSig, crypto: crypto, revs: revs}
}

func TestListHeads_InvalidHexRemoteIDReturnsUnknownVault(t *testing.T) {
	t.Parallel()
	revs := &stubRevisions{}
	adapter := build(portDeps{Revisions: revs})

	got, err := adapter.Execute(t.Context(), "not-hex!")

	if !errors.Is(err, ErrUnknownRemoteVault) || got != nil {
		t.Fatalf("ListHeads(invalid hex) = %v, %v, want nil, ErrUnknownRemoteVault", got, err)
	}
	if len(revs.calls) != 0 {
		t.Errorf("GetPage calls = %d, want 0", len(revs.calls))
	}
}

func TestListHeads_AuthorErrors(t *testing.T) {
	t.Parallel()
	vaultID := bytes.Repeat([]byte{0x0a}, 16)
	remoteID := hex.EncodeToString(vaultID)
	chainBytes, _ := createTestChain(t)

	idErr := errors.New("identity read failed")
	if _, err := build(portDeps{Identity: &stubIdentity{err: idErr}}).Execute(t.Context(), remoteID); !errors.Is(err, idErr) {
		t.Errorf("identity error = %v, want %v", err, idErr)
	}

	chainErr := errors.New("chain read failed")
	if _, err := build(portDeps{
		Identity: &stubIdentity{id: session.Identity{Chain: chainBytes}},
		Chain:    &stubChain{err: chainErr},
	}).Execute(t.Context(), remoteID); !errors.Is(err, chainErr) {
		t.Errorf("chain error = %v, want %v", err, chainErr)
	}

	if _, err := build(portDeps{
		Identity: &stubIdentity{id: session.Identity{Chain: chainBytes}},
		Chain:    &stubChain{chain: []byte("corrupt-chain")},
	}).Execute(t.Context(), remoteID); err == nil {
		t.Error("corrupt server chain error = nil, want error")
	}
}

func TestListHeads_CatalogAndKeyErrors(t *testing.T) {
	t.Parallel()
	vaultID := bytes.Repeat([]byte{0x0b}, 16)
	otherVaultID := bytes.Repeat([]byte{0x0c}, 16)
	remoteID := hex.EncodeToString(vaultID)
	key0 := [32]byte{1, 2, 3}

	t.Run("catalog fetch error", func(t *testing.T) {
		deps := createBaseDeps(t, vaultID, vaultlink.CatalogBody{Key: key0[:]}).deps
		catErr := errors.New("catalog unavailable")
		deps.Catalog = &stubCatalog{err: catErr}
		if _, err := build(deps).Execute(t.Context(), remoteID); !errors.Is(err, catErr) {
			t.Errorf("error = %v, want %v", err, catErr)
		}
	})

	t.Run("catalog check error", func(t *testing.T) {
		deps := createBaseDeps(t, vaultID, vaultlink.CatalogBody{Key: key0[:]}).deps
		deps.CatalogFormat = stubCatalogFormat{checkErr: errors.New("bad entry")}
		if _, err := build(deps).Execute(t.Context(), remoteID); !errors.Is(err, vaultlink.ErrInvalidCatalog) {
			t.Errorf("error = %v, want ErrInvalidCatalog", err)
		}
	})

	t.Run("vault not in catalog", func(t *testing.T) {
		deps := createBaseDeps(t, otherVaultID, vaultlink.CatalogBody{Key: key0[:]}).deps
		if _, err := build(deps).Execute(t.Context(), remoteID); !errors.Is(err, ErrUnknownRemoteVault) {
			t.Errorf("error = %v, want ErrUnknownRemoteVault", err)
		}
	})

	t.Run("crypto open error wraps version and cause", func(t *testing.T) {
		base := createBaseDeps(t, vaultID, vaultlink.CatalogBody{Key: key0[:]})
		deps, crypto := base.deps, base.crypto
		openErr := errors.New("cannot decrypt")
		crypto.err = openErr
		_, err := build(deps).Execute(t.Context(), remoteID)
		if !errors.Is(err, openErr) {
			t.Errorf("error = %v, want wrapped %v", err, openErr)
		}
	})

	t.Run("invalid catalog body JSON", func(t *testing.T) {
		base := createBaseDeps(t, vaultID, vaultlink.CatalogBody{Key: key0[:]})
		deps, crypto := base.deps, base.crypto
		crypto.plain = []byte("{not-json")
		if _, err := build(deps).Execute(t.Context(), remoteID); err == nil {
			t.Error("error = nil, want parse error")
		}
	})

	t.Run("wrong key size in catalog body", func(t *testing.T) {
		deps := createBaseDeps(t, vaultID, vaultlink.CatalogBody{
			Keys: []vaultlink.VaultKey{{Epoch: 0, Key: bytes.Repeat([]byte{0x09}, 31)}},
		}).deps
		if _, err := build(deps).Execute(t.Context(), remoteID); !errors.Is(err, ErrUnknownRemoteVault) {
			t.Errorf("error = %v, want ErrUnknownRemoteVault", err)
		}
	})
}

func TestListHeads_UsesLastMatchingCatalogEntryAndPaginates(t *testing.T) {
	t.Parallel()
	vaultID := bytes.Repeat([]byte{0x0d}, 16)
	otherVaultID := bytes.Repeat([]byte{0x0e}, 16)
	remoteID := hex.EncodeToString(vaultID)

	var key0, key1 [32]byte
	copy(key0[:], bytes.Repeat([]byte{0x21}, 32))
	copy(key1[:], bytes.Repeat([]byte{0x22}, 32))

	body := vaultlink.CatalogBody{
		Name: "Notes",
		Keys: []vaultlink.VaultKey{
			{Epoch: 0, Key: key0[:]},
			{Epoch: 1, Key: key1[:]},
		},
	}
	base := createBaseDeps(t, vaultID, body)
	deps, deviceSignKey, validSig, crypto, revs := base.deps, base.deviceSignKey, base.validSig, base.crypto, base.revs

	catFormat := stubCatalogFormat{validSig: validSig}
	entry1 := &vaultlink.CatalogEntry{
		Version:         1,
		VaultID:         vaultID,
		IsCreatingVault: true,
		AuthorKey:       deviceSignKey,
		Signature:       validSig,
		EncryptedBody:   []byte("older-body"),
	}
	id1 := catFormat.GetEntryID(entry1)
	entry2 := &vaultlink.CatalogEntry{
		Version:       2,
		PrevHash:      id1[:],
		VaultID:       otherVaultID,
		AuthorKey:     deviceSignKey,
		Signature:     validSig,
		EncryptedBody: []byte("other-vault-body"),
	}
	id2 := catFormat.GetEntryID(entry2)
	entry3 := &vaultlink.CatalogEntry{
		Version:       3,
		PrevHash:      id2[:],
		VaultID:       vaultID,
		AuthorKey:     deviceSignKey,
		Signature:     validSig,
		EncryptedBody: []byte("latest-body-v3"),
	}
	deps.Catalog = &stubCatalog{entries: []*vaultlink.CatalogEntry{entry1, entry2, entry3}}

	liveEpoch0 := createLiveStoredRevision(t, vaultID, bytes.Repeat([]byte{0x01}, 16), deviceSignKey, validSig, key0, 0, 1, "a.md", "hash-a")
	deletedRev := createLiveStoredRevision(t, vaultID, bytes.Repeat([]byte{0x02}, 16), deviceSignKey, validSig, key0, 0, 2, "deleted.md", "hash-del")
	deletedRev.Revision.IsDeleted = true
	unknownEpoch := createLiveStoredRevision(t, vaultID, bytes.Repeat([]byte{0x03}, 16), deviceSignKey, validSig, key0, 9, 3, "unknown-epoch.md", "hash-u")
	badSigRev := createLiveStoredRevision(t, vaultID, bytes.Repeat([]byte{0x04}, 16), deviceSignKey, bytes.Repeat([]byte{0x99}, 64), key0, 0, 4, "bad-sig.md", "hash-b")
	liveEpoch1 := createLiveStoredRevision(t, vaultID, bytes.Repeat([]byte{0x05}, 16), deviceSignKey, validSig, key1, 1, 5, "dir/b.md", "hash-b-live")

	revs.pages = []note.RevisionPage{
		{
			Changes: []*note.StoredRevision{
				nil,
				{Revision: nil, Seq: 1},
				liveEpoch0,
				deletedRev,
				unknownEpoch,
			},
			NextSeq: 10,
			HasMore: true,
		},
		{
			Changes: []*note.StoredRevision{
				badSigRev,
				liveEpoch1,
			},
			NextSeq: 20,
			HasMore: false,
		},
	}

	got, err := build(deps).Execute(t.Context(), remoteID)
	if err != nil {
		t.Fatalf("ListHeads() error = %v", err)
	}

	wantContext := vaultlink.GetCatalogContext(vaultID, 3)
	if !bytes.Equal(crypto.lastContext, wantContext) {
		t.Errorf("OpenData context = %x, want %x", crypto.lastContext, wantContext)
	}
	if !bytes.Equal(crypto.lastSealed, []byte("latest-body-v3")) {
		t.Errorf("OpenData sealed = %q, want %q", crypto.lastSealed, "latest-body-v3")
	}

	if len(revs.calls) != 2 {
		t.Fatalf("GetPage calls = %d, want 2", len(revs.calls))
	}
	if !bytes.Equal(revs.calls[0].vaultID, vaultID) || revs.calls[0].since != 0 || revs.calls[0].limit != 0 {
		t.Errorf("call[0] = %+v, want vaultID=%x since=0 limit=0", revs.calls[0], vaultID)
	}
	if !bytes.Equal(revs.calls[1].vaultID, vaultID) || revs.calls[1].since != 10 || revs.calls[1].limit != 0 {
		t.Errorf("call[1] = %+v, want vaultID=%x since=10 limit=0", revs.calls[1], vaultID)
	}

	want := []ports.Head{
		{Path: "a.md", Hash: "hash-a"},
		{Path: "dir/b.md", Hash: "hash-b-live"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("ListHeads() = %+v, want %+v", got, want)
	}
}

func TestListHeads_PageErrorPropagates(t *testing.T) {
	t.Parallel()
	vaultID := bytes.Repeat([]byte{0x0f}, 16)
	remoteID := hex.EncodeToString(vaultID)
	key0 := [32]byte{5, 6, 7}
	base := createBaseDeps(t, vaultID, vaultlink.CatalogBody{Key: key0[:]})
	deps, revs := base.deps, base.revs

	pageErr := errors.New("revisions read failed")
	revs.pages = []note.RevisionPage{{NextSeq: 4, HasMore: true}}
	revs.errs = []error{nil, pageErr}

	got, err := build(deps).Execute(t.Context(), remoteID)
	if !errors.Is(err, pageErr) || got != nil {
		t.Errorf("ListHeads() = %v, %v, want nil, %v", got, err, pageErr)
	}
	if len(revs.calls) != 2 {
		t.Errorf("GetPage calls = %d, want 2", len(revs.calls))
	}
}

type protocolPageFormat struct{ stubRevisionFormat }

func (protocolPageFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	return syncprotocol.CheckPage(pages, since, next, hasMore)
}

func TestListHeads_StuckPageReturnsError(t *testing.T) {
	t.Parallel()
	vaultID := bytes.Repeat([]byte{0x10}, 16)
	remoteID := hex.EncodeToString(vaultID)
	key0 := [32]byte{8, 9, 10}
	base := createBaseDeps(t, vaultID, vaultlink.CatalogBody{Key: key0[:]})
	deps, validSig, revs := base.deps, base.validSig, base.revs
	deps.RevisionFormat = protocolPageFormat{stubRevisionFormat{validSig: validSig}}
	revs.pages = []note.RevisionPage{{NextSeq: 0, HasMore: true}, {NextSeq: 0, HasMore: true}}

	got, err := build(deps).Execute(t.Context(), remoteID)

	if !errors.Is(err, syncprotocol.ErrPageStuck) || got != nil {
		t.Errorf("ListHeads() = %v, %v, want nil, ErrPageStuck", got, err)
	}
	if len(revs.calls) != 1 {
		t.Errorf("GetPage calls = %d, want 1", len(revs.calls))
	}
}

func TestListHeads_OmitsHeadWhoseMetadataAPullRejects(t *testing.T) {
	t.Parallel()
	vaultID := bytes.Repeat([]byte{0x0d}, 16)
	var key0 [32]byte
	copy(key0[:], bytes.Repeat([]byte{0x21}, 32))
	body := vaultlink.CatalogBody{Name: "Notes", Keys: []vaultlink.VaultKey{{Epoch: 0, Key: key0[:]}}}
	base := createBaseDeps(t, vaultID, body)
	deps, deviceSignKey, validSig, revs := base.deps, base.deviceSignKey, base.validSig, base.revs

	valid := createLiveStoredRevision(t, vaultID, bytes.Repeat([]byte{0x01}, 16), deviceSignKey, validSig, key0, 0, 1, "ok.md", "hash-ok")
	shortKey := createLiveStoredRevision(t, vaultID, bytes.Repeat([]byte{0x02}, 16), deviceSignKey, validSig, key0, 0, 2, "short-key.md", "hash-short")
	sealed, err := syncformat.New().SealVaultMeta(rand.Reader, key0, vaultID, shortKey.Revision.FileID, note.Meta{
		Path: "short-key.md", Size: 12, Hash: "hash-short", Key: bytes.Repeat([]byte{0x42}, 31), Kind: note.KindMarkdown,
	})
	if err != nil {
		t.Fatal(err)
	}
	shortKey.Revision.EncryptedMeta = sealed
	id := stubRevisionFormat{validSig: validSig}.GetRevisionID(shortKey.Revision)
	shortKey.ID = id[:]
	badPath := createLiveStoredRevision(t, vaultID, bytes.Repeat([]byte{0x03}, 16), deviceSignKey, validSig, key0, 0, 3, "../escape.md", "hash-path")
	revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{valid, shortKey, badPath}, NextSeq: 3}}

	got, err := build(deps).Execute(t.Context(), hex.EncodeToString(vaultID))
	if err != nil {
		t.Fatalf("ListHeads() error = %v", err)
	}

	want := []ports.Head{{Path: "ok.md", Hash: "hash-ok"}}
	if len(got) != 1 || got[0] != want[0] {
		t.Errorf("ListHeads() = %+v, want %+v", got, want)
	}
}
