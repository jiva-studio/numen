package share

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/readshares"
)

const unitShareVault domain.VaultID = "share-unit-vault"

const (
	changeTries = 3
	rewrapTries = 3
	rewrapBatch = 100
)

type stubChain struct {
	ports.Chain
	chain []byte
	err   error
}

func (s *stubChain) GetAccountChain(_ context.Context) ([]byte, error) {
	if s.err != nil {
		return nil, s.err
	}
	return slices.Clone(s.chain), nil
}

// hostSealLimit is the most plaintext the host seals in one SealData call (hostendpoint maxSealPlain).
const hostSealLimit = 32 << 10

var errOverHostSealLimit = errors.New("the data to seal has at most 32 KiB")

type stubCrypto struct {
	sealErr error
	openErr error
}

func (s *stubCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	if s.sealErr != nil {
		return nil, s.sealErr
	}
	if len(plain) > hostSealLimit {
		return nil, errOverHostSealLimit
	}
	return slices.Concat([]byte("S:"), dataContext, []byte("|"), plain), nil
}

func (s *stubCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	prefix := slices.Concat([]byte("S:"), dataContext, []byte("|"))
	if !bytes.HasPrefix(sealed, prefix) {
		return nil, errors.New("crypto context mismatch")
	}
	return slices.Clone(sealed[len(prefix):]), nil
}

func computeTestSig(key, message []byte) []byte {
	first := sha256.Sum256(slices.Concat(key, message))
	second := sha256.Sum256(slices.Concat(message, key))
	return slices.Concat(first[:], second[:])
}

type stubIdentity struct {
	id      session.Identity
	idErr   error
	idErrAt int
	idCalls int
	signErr error
}

func (s *stubIdentity) GetPublicIdentity(_ context.Context) (session.Identity, error) {
	s.idCalls++
	if s.idErr != nil && (s.idErrAt == 0 || s.idCalls == s.idErrAt) {
		return session.Identity{}, s.idErr
	}
	return s.id, nil
}

func (s *stubIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	if s.signErr != nil {
		return nil, s.signErr
	}
	return computeTestSig(s.id.DeviceSignKey, message), nil
}

type stubLinks struct {
	ports.Links
	link      vaultlink.Link
	readErr   error
	readCalls int
}

func (s *stubLinks) ReadLink(_ context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	s.readCalls++
	if s.readErr != nil {
		return vaultlink.Link{}, s.readErr
	}
	return s.link, nil
}

type stubShareStates struct {
	states     []domainshare.Progress
	readErr    error
	writeErr   error
	writeErrAt int
	writeCalls int
}

func (s *stubShareStates) ReadShareStates(_ context.Context, _ domain.VaultID) ([]domainshare.Progress, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return slices.Clone(s.states), nil
}

func (s *stubShareStates) WriteShareStates(_ context.Context, _ domain.VaultID, states []domainshare.Progress) error {
	s.writeCalls++
	if s.writeErr != nil && (s.writeErrAt == 0 || s.writeCalls == s.writeErrAt) {
		return s.writeErr
	}
	s.states = slices.Clone(states)
	return nil
}

type stubShareFormat struct {
	checkErr    error
	forceBadSig bool
}

func (f *stubShareFormat) CheckEntry(_ *domainshare.LogEntry) error { return f.checkErr }

func (f *stubShareFormat) GetEntryID(entry *domainshare.LogEntry) [32]byte {
	return sha256.Sum256(fmt.Appendf(nil, "%x:%d:%d:%x:%x:%x", entry.ShareRootID, entry.Version, entry.Kind, entry.PrevHash, entry.OwnerBody, entry.Signature))
}

func (f *stubShareFormat) GetEntryMessage(entry *domainshare.LogEntry) []byte {
	return fmt.Appendf(nil, "entry:%x:%d:%d:%x:%x", entry.ShareRootID, entry.Version, entry.Epoch, entry.PrevHash, entry.OwnerBody)
}

func (f *stubShareFormat) VerifySignature(key, signature, message []byte) bool {
	if f.forceBadSig {
		return false
	}
	return bytes.Equal(signature, computeTestSig(key, message))
}

type stubRevisionFormat struct {
	checkPageFn func(pages int, since, next uint64, hasMore bool) error
}

func (f *stubRevisionFormat) CheckRevision(_ *note.Revision) error { return nil }

func (f *stubRevisionFormat) GetRevisionID(rev *note.Revision) [32]byte {
	return sha256.Sum256(fmt.Appendf(nil, "%x:%x:%d:%x", rev.VaultID, rev.FileID, rev.FileVersion, rev.ParentID))
}

func (f *stubRevisionFormat) GetRevisionMessage(rev *note.Revision) []byte {
	return fmt.Appendf(nil, "rev:%x:%x:%d:%x:%x", rev.VaultID, rev.FileID, rev.FileVersion, rev.ShareRootID, rev.EncryptedMeta)
}

func (f *stubRevisionFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	if f.checkPageFn != nil {
		return f.checkPageFn(pages, since, next, hasMore)
	}
	return nil
}

func (f *stubRevisionFormat) VerifySignature(key, signature, message []byte) bool {
	return bytes.Equal(signature, computeTestSig(key, message))
}

type stubShareOwner struct {
	summaries     []domainshare.Summary
	later         []domainshare.Summary
	listErr       error
	logs          map[string][]*domainshare.LogEntry
	logChain      []byte
	getLogErr     error
	lastSince     uint64
	getLogCalls   int
	appendFn      func(call int, entry *domainshare.LogEntry) (bool, error)
	appendCalls   int
	appended      []*domainshare.LogEntry
	appendedSeals [][]*domainshare.MemberSeal
	readerChains  map[string][]byte
	chainsErr     error
	chainRoots    [][]byte
	readerRevokes uint64
	sentRevokes   []uint64
}

func (s *stubShareOwner) GetReaderChains(_ context.Context, _ []byte, roots [][]byte) (domainshare.ReaderChains, error) {
	s.chainRoots = append(s.chainRoots, roots...)
	if s.chainsErr != nil {
		return domainshare.ReaderChains{}, s.chainsErr
	}
	found := map[string][]byte{}
	for _, root := range roots {
		if chain, isFound := s.readerChains[hex.EncodeToString(root)]; isFound {
			found[hex.EncodeToString(root)] = chain
		}
	}
	return domainshare.ReaderChains{Chains: found, ReaderRevokes: s.readerRevokes}, nil
}

func (s *stubShareOwner) ListOwnedShares(_ context.Context) ([]domainshare.Summary, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	listed := slices.Clone(s.summaries)
	if s.later != nil {
		s.summaries, s.later = s.later, nil
	}
	return listed, nil
}

func (s *stubShareOwner) GetLog(_ context.Context, shareID []byte, sinceVersion uint64) (domainshare.LogPage, error) {
	s.lastSince = sinceVersion
	s.getLogCalls++
	if s.getLogErr != nil {
		return domainshare.LogPage{}, s.getLogErr
	}
	var entries []*domainshare.LogEntry
	for _, entry := range s.logs[hex.EncodeToString(shareID)] {
		if entry.Version > sinceVersion {
			entries = append(entries, entry)
		}
	}
	return domainshare.LogPage{Entries: entries, OwnerChain: slices.Clone(s.logChain), Seal: nil}, nil
}

func (s *stubShareOwner) AppendLogEntry(_ context.Context, entry *domainshare.LogEntry, seals []*domainshare.MemberSeal, readerRevokes uint64) (bool, error) {
	s.appendCalls++
	s.sentRevokes = append(s.sentRevokes, readerRevokes)
	s.appended = append(s.appended, entry)
	s.appendedSeals = append(s.appendedSeals, seals)
	if s.appendFn != nil {
		return s.appendFn(s.appendCalls, entry)
	}
	key := hex.EncodeToString(entry.ShareRootID)
	if s.logs == nil {
		s.logs = map[string][]*domainshare.LogEntry{}
	}
	s.logs[key] = append(s.logs[key], entry)
	s.moveHead(entry)
	return true, nil
}

func (s *stubShareOwner) moveHead(entry *domainshare.LogEntry) {
	for i := range s.summaries {
		if bytes.Equal(s.summaries[i].ShareRootID, entry.ShareRootID) {
			s.summaries[i].HeadVersion, s.summaries[i].Epoch = entry.Version, entry.Epoch
			s.summaries[i].IsClosed = s.summaries[i].IsClosed || entry.Kind == domainshare.LogClose
		}
	}
}

type stubOwnedShares struct {
	rows   []domainshare.OwnedShare
	reads  int
	writes int
}

func (s *stubOwnedShares) ReadOwnedShares(context.Context) ([]domainshare.OwnedShare, error) {
	s.reads++
	return slices.Clone(s.rows), nil
}

func (s *stubOwnedShares) WriteOwnedShares(_ context.Context, rows []domainshare.OwnedShare) error {
	s.writes++
	s.rows = slices.Clone(rows)
	return nil
}

type stubRevisions struct {
	pages       []note.RevisionPage
	getPageErr  error
	pageCalls   int
	pageSinces  []uint64
	commitFn    func(call int, batch []*note.Revision) (note.CommitResult, error)
	commitCalls int
	batches     [][]*note.Revision
}

func (s *stubRevisions) GetPage(_ context.Context, _ []byte, since uint64, _ uint32) (note.RevisionPage, error) {
	s.pageCalls++
	s.pageSinces = append(s.pageSinces, since)
	if s.getPageErr != nil {
		return note.RevisionPage{}, s.getPageErr
	}
	if s.pageCalls-1 < len(s.pages) {
		return s.pages[s.pageCalls-1], nil
	}
	return note.RevisionPage{}, nil
}

func (s *stubRevisions) Commit(_ context.Context, _ []byte, revisions []*note.Revision) (note.CommitResult, error) {
	s.commitCalls++
	s.batches = append(s.batches, slices.Clone(revisions))
	if s.commitFn != nil {
		return s.commitFn(s.commitCalls, revisions)
	}
	return note.CommitResult{IsCommitted: true}, nil
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time                                { return c.now }
func (c fixedClock) Wait(_ context.Context, _ time.Duration) error { return nil }

type limitRandom struct {
	remaining int
	next      byte
	err       error
}

func (r *limitRandom) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, r.err
	}
	n := min(len(p), r.remaining)
	for i := range n {
		r.next++
		p[i] = r.next
	}
	r.remaining -= n
	if n < len(p) {
		return n, r.err
	}
	return n, nil
}

type testAccount struct {
	chain     []byte
	deviceKey []byte
}

func newTestAccount(t *testing.T) testAccount {
	t.Helper()
	at := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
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
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(recovery, dev.Public(), "Laptop", at.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return testAccount{chain: chain.Bytes(), deviceKey: dev.Public().Sign}
}

type shareEnv struct {
	acc       testAccount
	remote    []byte
	vaultKey0 [32]byte
	vaultKey1 [32]byte
	shares    *stubShareOwner
	shareFmt  *stubShareFormat
	revFmt    *stubRevisionFormat
	revs      *stubRevisions
	chain     *stubChain
	crypto    *stubCrypto
	id        *stubIdentity
	links     *stubLinks
	states    *stubShareStates
	owned     *stubOwnedShares
	health    *stubHealth
	deps      unitSources
}

func newShareEnv(t *testing.T) *shareEnv {
	t.Helper()
	acc := newTestAccount(t)
	remote := []byte{0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xa0, 0xb0, 0xc0, 0xd0, 0xe0, 0xf0, 0x01}
	var vk0, vk1 [32]byte
	for i := range vk0 {
		vk0[i] = byte(i + 1)
		vk1[i] = byte(i + 101)
	}
	crypto := &stubCrypto{}
	sealed0, later, err := vaultlink.SealKeys(t.Context(), crypto, remote, []vaultlink.VaultKey{
		{Epoch: 0, Key: vk0[:]},
		{Epoch: 1, Key: vk1[:]},
	})
	if err != nil {
		t.Fatal(err)
	}
	links := &stubLinks{
		link: vaultlink.Link{
			RemoteVaultID: hex.EncodeToString(remote),
			SealedKey:     sealed0,
			LaterKeys:     later,
			CatalogName:   "My Vault",
			Kind:          vaultlink.KindOwn,
		},
	}
	shares := &stubShareOwner{logs: map[string][]*domainshare.LogEntry{}, logChain: acc.chain}
	shareFmt := &stubShareFormat{}
	revFmt := &stubRevisionFormat{}
	revs := &stubRevisions{}
	chain := &stubChain{chain: acc.chain}
	id := &stubIdentity{id: session.Identity{DeviceSignKey: acc.deviceKey, Chain: acc.chain}}
	states := &stubShareStates{}
	owned := &stubOwnedShares{}
	reported := &stubHealth{items: map[string]health.Item{}}
	deps := unitSources{
		Read: readshares.Deps{
			OwnedShares: owned,
			Shares:      shares,
			ShareFormat: shareFmt,
			Crypto:      crypto,
			Identity:    id,
			Links:       links,
			States:      states,
			Random:      rand.Reader,
		},
		ReaderChains:   shares,
		RevisionFormat: revFmt,
		Revisions:      revs,
		Chain:          chain,
		Health:         reported,
		Clock:          fixedClock{now: time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)},
	}
	return &shareEnv{
		acc: acc, remote: remote, vaultKey0: vk0, vaultKey1: vk1,
		shares: shares, shareFmt: shareFmt, revFmt: revFmt, revs: revs,
		chain: chain, crypto: crypto, id: id, links: links, states: states, owned: owned, health: reported, deps: deps,
	}
}

func (e *shareEnv) makeCreateEntry(t *testing.T, shareID []byte, folder string, key [32]byte) *domainshare.LogEntry {
	t.Helper()
	commitment := domainshare.GetKeyCommitment(key, shareID, 0)
	entry := &domainshare.LogEntry{
		ShareRootID: shareID, VaultID: e.remote, Version: 1, Epoch: 0, Kind: domainshare.LogCreate, AuthorKey: e.acc.deviceKey,
		KeyCommitment: commitment[:],
	}
	e.signEntry(t, entry, domainshare.OwnerBody{Folder: folder, Key: key[:]})
	return entry
}

func (e *shareEnv) makeNextEntry(t *testing.T, prev *domainshare.LogEntry, kind domainshare.LogKind, subject []byte, body domainshare.OwnerBody) *domainshare.LogEntry {
	t.Helper()
	prevID := e.shareFmt.GetEntryID(prev)
	entry := &domainshare.LogEntry{
		ShareRootID: prev.ShareRootID, Version: prev.Version + 1, PrevHash: prevID[:], Epoch: prev.Epoch, Kind: kind, SubjectKey: subject,
		AuthorKey: e.acc.deviceKey,
	}
	e.signEntry(t, entry, body)
	return entry
}

func (e *shareEnv) signEntry(t *testing.T, entry *domainshare.LogEntry, body domainshare.OwnerBody) {
	t.Helper()
	rawBody, err := body.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if entry.OwnerBody, err = e.crypto.SealData(t.Context(), domainshare.GetOwnerBodyContext(entry.ShareRootID, entry.Version), rawBody); err != nil {
		t.Fatal(err)
	}
	entry.Signature = computeTestSig(e.acc.deviceKey, e.shareFmt.GetEntryMessage(entry))
}

func (e *shareEnv) makeStoredRevision(t *testing.T, fileID []byte, path string, fileVersion uint64, epoch uint32, vaultKey [32]byte) *note.StoredRevision {
	t.Helper()
	revKey := make([]byte, 32)
	for i := range revKey {
		revKey[i] = byte(i + 50)
	}
	sealed, err := note.SealMeta(rand.Reader, vaultKey, e.remote, fileID, note.Meta{
		Path: path, Size: 42, MTime: 1000, Hash: "abc", Key: revKey, Kind: note.KindMarkdown,
	})
	if err != nil {
		t.Fatal(err)
	}
	rev := &note.Revision{
		VaultID:       e.remote,
		FileID:        fileID,
		BlobID:        []byte("blob-id"),
		BlobHash:      []byte("blob-hash"),
		BlobSize:      42,
		EncryptedMeta: sealed,
		PathHash:      []byte("path-hash"),
		Epoch:         epoch,
		AuthorKey:     e.acc.deviceKey,
		FileVersion:   fileVersion,
	}
	rev.Signature = computeTestSig(e.acc.deviceKey, e.revFmt.GetRevisionMessage(rev))
	revID := e.revFmt.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: revID[:], Seq: fileVersion}
}

func TestGetRemoteAndRewrapFolder_ReadTheLinkAndTheAuthors(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")

	t.Run("getRemote maps not connected, received, bad hex, read error, and valid link", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		got, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault)
		if err != nil || !bytes.Equal(got, env.remote) {
			t.Fatalf("getRemote valid got (%x, %v), want (%x, nil)", got, err, env.remote)
		}

		env.links.readErr = vaultlink.ErrNotConnected
		if _, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault); !errors.Is(err, domainshare.ErrNotConnected) {
			t.Fatalf("err = %v, want ErrNotConnected", err)
		}

		env.links.readErr = sentinel
		if _, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}

		env.links.readErr = nil
		env.links.link.Kind = vaultlink.KindReceived
		if _, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault); !errors.Is(err, domainshare.ErrReceivedVault) {
			t.Fatalf("err = %v, want ErrReceivedVault", err)
		}

		env.links.link.Kind = vaultlink.KindOwn
		env.links.link.RemoteVaultID = "not-hex!"
		if _, err := newReadShares(env.deps).GetRemote(t.Context(), unitShareVault); err == nil {
			t.Fatalf("expected hex decode error")
		}
	})

	t.Run("RewrapFolder handles identity, chain, and trust errors of the authors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		root := domainshare.Root{ID: bytes.Repeat([]byte{6}, 16), VaultID: env.remote, Folder: "Docs", Keys: domainshare.Keys{}.Add(0, [32]byte{1}), Version: 1}
		rewrapFolder := func() error { return NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root) }

		if err := rewrapFolder(); err != nil {
			t.Fatalf("RewrapFolder err = %v, want nil", err)
		}

		env.id.idErr = sentinel
		if err := rewrapFolder(); !errors.Is(err, sentinel) {
			t.Fatalf("identity err = %v, want %v", err, sentinel)
		}

		env.id.idErr = nil
		env.chain.err = sentinel
		if err := rewrapFolder(); !errors.Is(err, sentinel) {
			t.Fatalf("chain err = %v, want %v", err, sentinel)
		}

		env.chain.err = nil
		env.chain.chain = []byte("invalid-chain")
		if err := rewrapFolder(); err == nil {
			t.Fatalf("expected invalid chain error")
		}
	})
}

func TestReadShares_ExecuteAndReadRoot(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")

	t.Run("returns nil for not-connected and received vaults", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		env.links.readErr = vaultlink.ErrNotConnected
		roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
		if err != nil || roots != nil {
			t.Fatalf("not connected got (%+v, %v), want (nil, nil)", roots, err)
		}

		env.links.readErr = nil
		env.links.link.Kind = vaultlink.KindReceived
		roots, err = newReadShares(env.deps).Execute(t.Context(), unitShareVault)
		if err != nil || roots != nil {
			t.Fatalf("received got (%+v, %v), want (nil, nil)", roots, err)
		}
	})

	t.Run("propagates remote, list, states, identity errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		env.links.readErr = sentinel
		if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("readLink err = %v, want %v", err, sentinel)
		}

		env.links.readErr = nil
		env.shares.listErr = sentinel
		if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("list err = %v, want %v", err, sentinel)
		}

		env.shares.listErr = nil
		env.states.readErr = sentinel
		if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("states err = %v, want %v", err, sentinel)
		}

		env.states.readErr = nil
		env.id.idErr = sentinel
		if _, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault); !errors.Is(err, sentinel) {
			t.Fatalf("identity err = %v, want %v", err, sentinel)
		}
	})

	t.Run("filters by vault, selects last entry, sets since, normalizes folder, resolves phase and closed", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		shareA := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
		shareB := []byte{2, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
		otherVault := []byte{9, 9, 9, 9}
		var k0 [32]byte
		k0[0] = 7
		entryA1 := env.makeCreateEntry(t, shareA, "/Docs/", k0)
		entryA2 := env.makeNextEntry(t, entryA1, domainshare.LogClose, nil, domainshare.OwnerBody{})
		entryB1 := env.makeCreateEntry(t, shareB, "Notes", k0)

		env.shares.summaries = []domainshare.Summary{
			{ShareRootID: []byte("ignored"), VaultID: otherVault, HeadVersion: 1},
			{ShareRootID: shareA, VaultID: env.remote, HeadVersion: 2, IsClosed: false},
			{ShareRootID: shareB, VaultID: env.remote, HeadVersion: 1, IsClosed: true},
		}
		env.shares.logs[hex.EncodeToString(shareA)] = []*domainshare.LogEntry{entryA1, entryA2}
		env.shares.logs[hex.EncodeToString(shareB)] = []*domainshare.LogEntry{entryB1}
		env.states.states = []domainshare.Progress{{ShareRootID: hex.EncodeToString(shareA), Phase: domainshare.PhaseCreated}}

		roots, err := newReadShares(env.deps).Execute(t.Context(), unitShareVault)
		if err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if len(roots) != 2 {
			t.Fatalf("len(roots) = %d, want 2", len(roots))
		}
		if roots[0].Folder != "Docs" || roots[0].Version != 2 || !roots[0].IsClosed || roots[0].Phase != domainshare.PhaseCreated {
			t.Errorf("roots[0] = %+v", roots[0])
		}
		if roots[1].Folder != "Notes" || roots[1].Version != 1 || !roots[1].IsClosed || roots[1].Phase != domainshare.PhaseActive {
			t.Errorf("roots[1] = %+v", roots[1])
		}
		if env.shares.lastSince != 0 {
			t.Errorf("lastSince of a share with no cached state was %d, want 0", env.shares.lastSince)
		}
	})

	t.Run("readRoot follows the whole log of an uncached share and refuses a damaged one", func(t *testing.T) {
		t.Parallel()
		shareID := []byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
		var k0 [32]byte
		summary := domainshare.Summary{ShareRootID: shareID, VaultID: nil, HeadVersion: 1}
		readRoot := func(env *shareEnv, summary domainshare.Summary) (domainshare.Root, error) {
			summary.VaultID = env.remote
			env.shares.summaries = []domainshare.Summary{summary}
			roots, err := newReadShares(env.deps).ReadRemote(t.Context(), env.remote)
			if err != nil || len(roots) != 1 {
				return domainshare.Root{}, err
			}
			return roots[0], nil
		}

		t.Run("an uncached share at version 3 is read from version 0", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			created := env.makeCreateEntry(t, shareID, "A", k0)
			renamed := env.makeNextEntry(t, created, domainshare.LogUpdate, nil, domainshare.OwnerBody{Folder: "B"})
			again := env.makeNextEntry(t, renamed, domainshare.LogUpdate, nil, domainshare.OwnerBody{Folder: "C"})
			env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{created, renamed, again}
			root, err := readRoot(env, domainshare.Summary{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 3})
			if err != nil || root.Version != 3 || root.Folder != "C" || env.shares.lastSince != 0 {
				t.Fatalf("got (v=%d, folder=%q, since=%d, err=%v), want (3, C, 0, nil)", root.Version, root.Folder, env.shares.lastSince, err)
			}
		})

		t.Run("GetLog error and empty log", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.shares.getLogErr = sentinel
			if _, err := readRoot(env, summary); !errors.Is(err, sentinel) {
				t.Fatalf("GetLog err = %v, want %v", err, sentinel)
			}

			env.shares.getLogErr = nil
			if _, err := readRoot(env, summary); err == nil || errors.Is(err, sentinel) {
				t.Fatalf("empty log err = %v, want the error of a log with no head", err)
			}
		})

		t.Run("bad server chain", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			entry := env.makeCreateEntry(t, shareID, "A", k0)
			env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
			env.shares.logChain = []byte("corrupt")
			if _, err := readRoot(env, summary); err == nil {
				t.Fatalf("expected bad chain error")
			}
		})

		t.Run("an entry that does not verify damages the log", func(t *testing.T) {
			t.Parallel()
			cases := []struct {
				name  string
				setup func(env *shareEnv, entry *domainshare.LogEntry)
			}{
				{"CheckEntry error", func(env *shareEnv, _ *domainshare.LogEntry) { env.shareFmt.checkErr = errors.New("bad") }},
				{"wrong ShareRootID", func(_ *shareEnv, entry *domainshare.LogEntry) { entry.ShareRootID = []byte("other-share-id00") }},
				{"short signature", func(_ *shareEnv, entry *domainshare.LogEntry) { entry.Signature = make([]byte, 63) }},
				{"untrusted author", func(_ *shareEnv, entry *domainshare.LogEntry) { entry.AuthorKey = make([]byte, 32) }},
				{"invalid signature", func(env *shareEnv, _ *domainshare.LogEntry) { env.shareFmt.forceBadSig = true }},
				{"key commitment of another key", func(env *shareEnv, entry *domainshare.LogEntry) {
					other := domainshare.GetKeyCommitment([32]byte{1}, shareID, 0)
					entry.KeyCommitment = other[:]
					entry.Signature = computeTestSig(env.acc.deviceKey, env.shareFmt.GetEntryMessage(entry))
				}},
			}
			for _, tc := range cases {
				env := newShareEnv(t)
				entry := env.makeCreateEntry(t, shareID, "A", k0)
				tc.setup(env, entry)
				env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
				if _, err := readRoot(env, summary); !errors.Is(err, domainshare.ErrDamagedLog) {
					t.Errorf("%s: err = %v, want ErrDamagedLog", tc.name, err)
				}
			}
		})

		t.Run("OpenData error and invalid owner body JSON", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			entry := env.makeCreateEntry(t, shareID, "A", k0)
			env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
			env.crypto.openErr = sentinel
			if _, err := readRoot(env, summary); !errors.Is(err, sentinel) {
				t.Fatalf("OpenData err = %v, want %v", err, sentinel)
			}

			env.crypto.openErr = nil
			badSealed, err := env.crypto.SealData(t.Context(), domainshare.GetOwnerBodyContext(shareID, 1), []byte("{bad-json"))
			if err != nil {
				t.Fatal(err)
			}
			entry.OwnerBody = badSealed
			entry.Signature = computeTestSig(env.acc.deviceKey, env.shareFmt.GetEntryMessage(entry))
			if _, err := readRoot(env, summary); err == nil {
				t.Fatalf("expected ParseOwnerBody error")
			}
		})
	})
}

func TestWriter_SignAppendChangePhaseAndGetShare(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	shareID := []byte{3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3}
	var key0 [32]byte
	key0[0] = 0x99

	t.Run("sign handles folder name, vault root catalog name, PrevHash, and errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		writer := newWriter(env.deps)
		var prev [32]byte
		prev[0] = 0xab

		// Version 1 with subfolder: PrevHash nil, ShareBody has folder basename, Links not read.
		e1, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{
			Kind: domainshare.LogCreate, VaultID: env.remote, Epoch: 0, Key: key0, Folder: "Work/Specs",
			Body: domainshare.OwnerBody{Folder: "Work/Specs", Key: key0[:]},
		})
		if err != nil {
			t.Fatalf("sign v1 err = %v", err)
		}
		if e1.PrevHash != nil || env.links.readCalls != 0 {
			t.Errorf("v1 PrevHash=%x linkReads=%d, want nil and 0", e1.PrevHash, env.links.readCalls)
		}
		if !domainshare.IsCommittedKey(key0, shareID, 0, e1.KeyCommitment) {
			t.Errorf("v1 KeyCommitment = %x, want the commitment to the key", e1.KeyCommitment)
		}
		body1, err := domainshare.OpenBody(key0, shareID, 0, e1.ShareBody)
		if err != nil || body1.Name != "Specs" {
			t.Errorf("ShareBody = (%+v, %v), want Name=Specs", body1, err)
		}

		// Version 2 with root folder "": PrevHash set, ShareBody uses link.CatalogName.
		e2, err := writer.Sign(t.Context(), unitShareVault, shareID, 2, prev, domainshare.LogDraft{
			Kind: domainshare.LogUpdate, VaultID: env.remote, Epoch: 0, Key: key0, Folder: "", Body: domainshare.OwnerBody{Folder: ""},
		})
		if err != nil {
			t.Fatalf("sign v2 err = %v", err)
		}
		if !bytes.Equal(e2.PrevHash, prev[:]) || env.links.readCalls != 1 {
			t.Errorf("v2 PrevHash=%x linkReads=%d, want prev and 1", e2.PrevHash, env.links.readCalls)
		}
		if e2.KeyCommitment != nil {
			t.Errorf("v2 KeyCommitment = %x, want none on an update", e2.KeyCommitment)
		}
		body2, err := domainshare.OpenBody(key0, shareID, 0, e2.ShareBody)
		if err != nil || body2.Name != "My Vault" {
			t.Errorf("root ShareBody = (%+v, %v), want Name=My Vault", body2, err)
		}

		// Error paths in sign: SealData, ReadLink for root, SealBody random, GetPublicIdentity, SignAsDevice.
		env.crypto.sealErr = sentinel
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "A", Body: domainshare.OwnerBody{Folder: "A"}}); !errors.Is(err, sentinel) {
			t.Fatalf("SealData err = %v, want %v", err, sentinel)
		}
		env.crypto.sealErr = nil

		env.links.readErr = sentinel
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "", Body: domainshare.OwnerBody{Folder: ""}}); !errors.Is(err, sentinel) {
			t.Fatalf("getShareName ReadLink err = %v, want %v", err, sentinel)
		}
		env.links.readErr = nil

		env.deps.Read.Random = &limitRandom{remaining: 0, err: sentinel}
		writer = newWriter(env.deps)
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "A", Body: domainshare.OwnerBody{Folder: "A"}}); !errors.Is(err, sentinel) {
			t.Fatalf("SealBody random err = %v, want %v", err, sentinel)
		}
		env.deps.Read.Random = rand.Reader
		writer = newWriter(env.deps)

		env.id.idErr = sentinel
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "A", Body: domainshare.OwnerBody{Folder: "A"}}); !errors.Is(err, sentinel) {
			t.Fatalf("GetPublicIdentity err = %v, want %v", err, sentinel)
		}
		env.id.idErr = nil

		env.id.signErr = sentinel
		if _, err := writer.Sign(t.Context(), unitShareVault, shareID, 1, prev, domainshare.LogDraft{Epoch: 0, Key: key0, Folder: "A", Body: domainshare.OwnerBody{Folder: "A"}}); !errors.Is(err, sentinel) {
			t.Fatalf("SignAsDevice err = %v, want %v", err, sentinel)
		}
	})

	t.Run("appendEntry maps ErrReaderNotAdded, other error, uncommitted, and committed", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		writer := newWriter(env.deps)
		entry := &domainshare.LogEntry{ShareRootID: shareID}

		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) {
			return false, fmt.Errorf("wrapped: %w", domainshare.ErrReaderNotAdded)
		}
		if err := writer.Append(t.Context(), entry, nil, 0); !errors.Is(err, domainshare.ErrReaderNotAdded) {
			t.Fatalf("err = %v, want ErrReaderNotAdded", err)
		}

		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, sentinel }
		if err := writer.Append(t.Context(), entry, nil, 0); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}

		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, nil }
		if err := writer.Append(t.Context(), entry, nil, 0); err == nil || errors.Is(err, domainshare.ErrReaderNotAdded) {
			t.Fatalf("err = %v, want the error of an entry another device appended first", err)
		}

		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return true, nil }
		if err := writer.Append(t.Context(), entry, nil, 0); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
	})

	t.Run("change retries on errMoved, returns ErrLogBusy after changeTries, and stops on other errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		entry := env.makeCreateEntry(t, shareID, "Docs", key0)
		env.shares.summaries = []domainshare.Summary{{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 1}}
		env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}
		writer := newWriter(env.deps)
		at := domainshare.FolderRef{Vault: unitShareVault, Folder: "Docs", Missing: domainshare.ErrNotShared}
		validBuild := func(root domainshare.Root) (domainshare.LogDraft, error) {
			key, _ := root.GetKey()
			return domainshare.LogDraft{Kind: domainshare.LogUpdate, VaultID: nil, Epoch: root.Epoch, Key: key, Folder: root.Folder, Body: domainshare.OwnerBody{Folder: root.Folder}}, nil
		}

		// Succeeds on 3rd attempt.
		env.shares.appendFn = func(call int, got *domainshare.LogEntry) (bool, error) {
			if got.Version != 2 {
				t.Errorf("version = %d, want 2", got.Version)
			}
			return call == 3, nil
		}
		if _, err := writer.Change(t.Context(), at, validBuild); err != nil {
			t.Fatalf("change retry err = %v, want nil", err)
		}
		if env.shares.appendCalls != 3 {
			t.Fatalf("appendCalls = %d, want 3", env.shares.appendCalls)
		}

		// Fails all 3 attempts -> ErrLogBusy.
		env.shares.appendCalls = 0
		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, nil }
		if _, err := writer.Change(t.Context(), at, validBuild); !errors.Is(err, domainshare.ErrLogBusy) {
			t.Fatalf("err = %v, want ErrLogBusy", err)
		}
		if env.shares.appendCalls != changeTries {
			t.Fatalf("appendCalls = %d, want %d", env.shares.appendCalls, changeTries)
		}

		// Non-errMoved error stops immediately without retrying.
		env.shares.appendCalls = 0
		env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, sentinel }
		if _, err := writer.Change(t.Context(), at, validBuild); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want %v", err, sentinel)
		}
		if env.shares.appendCalls != 1 {
			t.Fatalf("appendCalls = %d, want 1", env.shares.appendCalls)
		}

		// build error stops immediately.
		if _, err := writer.Change(t.Context(), at, func(_ domainshare.Root) (domainshare.LogDraft, error) { return domainshare.LogDraft{}, sentinel }); !errors.Is(err, sentinel) {
			t.Fatalf("build err = %v, want %v", err, sentinel)
		}

		// sign error stops immediately.
		env.shares.appendCalls = 0
		env.id.signErr = sentinel
		if _, err := writer.Change(t.Context(), at, validBuild); !errors.Is(err, sentinel) || env.shares.appendCalls != 0 {
			t.Fatalf("sign err = %v with %d appends, want %v and none", err, env.shares.appendCalls, sentinel)
		}
		env.id.signErr = nil

		// getRoot missing error stops immediately.
		if _, err := writer.Change(t.Context(), domainshare.FolderRef{Vault: unitShareVault, Folder: "Other", Missing: domainshare.ErrNotShared}, validBuild); !errors.Is(err, domainshare.ErrNotShared) {
			t.Fatalf("missing err = %v, want ErrNotShared", err)
		}
	})

	t.Run("setPhase and dropPhase preserve other shares and propagate store errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		otherHex := hex.EncodeToString([]byte{9, 9, 9, 9})
		env.states.states = []domainshare.Progress{
			{ShareRootID: otherHex, Phase: domainshare.PhaseActive},
			{ShareRootID: hex.EncodeToString(shareID), Phase: domainshare.PhaseCreated},
		}

		if err := setPhase(t.Context(), env.states, unitShareVault, shareID, domainshare.PhaseRewrapped); err != nil {
			t.Fatalf("setPhase err = %v", err)
		}
		if len(env.states.states) != 2 || env.states.states[0].ShareRootID != otherHex || env.states.states[1].Phase != domainshare.PhaseRewrapped {
			t.Fatalf("states after setPhase = %+v", env.states.states)
		}

		if err := dropPhase(t.Context(), env.states, unitShareVault, shareID); err != nil {
			t.Fatalf("dropPhase err = %v", err)
		}
		if len(env.states.states) != 1 || env.states.states[0].ShareRootID != otherHex {
			t.Fatalf("states after dropPhase = %+v", env.states.states)
		}

		env.states.readErr = sentinel
		if err := setPhase(t.Context(), env.states, unitShareVault, shareID, domainshare.PhaseActive); !errors.Is(err, sentinel) {
			t.Fatalf("setPhase readErr = %v", err)
		}
		if err := dropPhase(t.Context(), env.states, unitShareVault, shareID); !errors.Is(err, sentinel) {
			t.Fatalf("dropPhase readErr = %v", err)
		}
	})

	t.Run("GetShare returns StateNotShared, StateCreating, StateActive, and propagates errors", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		overview, err := NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Unshared")
		if err != nil || overview.State != domainshare.StateNotShared || overview.Readers != nil {
			t.Fatalf("unshared got (%+v, %v)", overview, err)
		}

		readerRoot := bytes.Repeat([]byte{0x61}, 32)
		reader := domainshare.Reader{Root: readerRoot, Box: bytes.Repeat([]byte{0x62}, 32), Label: "Alice", Fingerprint: "fp-1"}
		created := env.makeCreateEntry(t, shareID, "Docs", key0)
		added := env.makeNextEntry(t, created, domainshare.LogAddReader, readerRoot, domainshare.OwnerBody{Reader: &reader})
		env.shares.summaries = []domainshare.Summary{{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 2}}
		env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{created, added}
		env.states.states = []domainshare.Progress{{ShareRootID: hex.EncodeToString(shareID), Phase: domainshare.PhaseCreated}}

		overview, err = NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs")
		if err != nil || overview.State != domainshare.StateCreating || len(overview.Readers) != 1 {
			t.Fatalf("creating got (%+v, %v)", overview, err)
		}

		env.states.states = nil
		overview, err = NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs")
		if err != nil || overview.State != domainshare.StateActive {
			t.Fatalf("active got (%+v, %v)", overview, err)
		}

		env.links.readErr = vaultlink.ErrNotConnected
		if _, err := NewGetShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, domainshare.ErrNotConnected) {
			t.Fatalf("not connected err = %v, want ErrNotConnected", err)
		}
	})
}

func TestCreateShare_ExecuteAndCreateErrors(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")

	t.Run("creates share, sets PhaseCreated then PhaseRewrapped, and rewraps files under folder", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		fileIn := []byte{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
		fileOut := []byte{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2}
		revIn := env.makeStoredRevision(t, fileIn, "Docs/readme.md", 1, 0, env.vaultKey0)
		revOut := env.makeStoredRevision(t, fileOut, "Other/note.md", 1, 0, env.vaultKey0)
		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{revIn, revOut}, HasMore: false}}

		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "/Docs/"); err != nil {
			t.Fatalf("CreateShare err = %v", err)
		}
		if len(env.shares.appended) != 1 || env.shares.appended[0].Kind != domainshare.LogCreate || env.shares.appended[0].Version != 1 {
			t.Fatalf("appended = %+v", env.shares.appended)
		}
		if len(env.revs.batches) != 1 || len(env.revs.batches[0]) != 1 {
			t.Fatalf("batches = %+v, want 1 batch of 1 revision", env.revs.batches)
		}
		committed := env.revs.batches[0][0]
		if !bytes.Equal(committed.FileID, fileIn) || committed.FileVersion != 2 || !bytes.Equal(committed.ParentID, revIn.ID) {
			t.Errorf("committed rev = %+v", committed)
		}
		if len(env.states.states) != 1 || env.states.states[0].Phase != domainshare.PhaseRewrapped {
			t.Errorf("final states = %+v, want PhaseRewrapped", env.states.states)
		}
	})

	t.Run("refuses not connected, received, nesting conflict, and read error", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		env.links.readErr = vaultlink.ErrNotConnected
		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, domainshare.ErrNotConnected) {
			t.Fatalf("not connected err = %v", err)
		}

		env.links.readErr = nil
		env.shares.listErr = sentinel
		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
			t.Fatalf("list err = %v", err)
		}

		env.shares.listErr = nil
		shareID := []byte{4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4}
		entry := env.makeCreateEntry(t, shareID, "Docs", [32]byte{1})
		env.shares.summaries = []domainshare.Summary{{ShareRootID: shareID, VaultID: env.remote, HeadVersion: 1}}
		env.shares.logs[hex.EncodeToString(shareID)] = []*domainshare.LogEntry{entry}

		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs/Sub"); !errors.Is(err, domainshare.ErrInsideShare) {
			t.Fatalf("nested inside err = %v, want ErrInsideShare", err)
		}
		if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, ""); !errors.Is(err, domainshare.ErrHoldsShare) {
			t.Fatalf("root holds share err = %v, want ErrHoldsShare", err)
		}
	})

	t.Run("create handles random, sign, setPhase, and append rollback errors", func(t *testing.T) {
		t.Parallel()
		t.Run("random fails on shareID", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.deps.Read.Random = &limitRandom{remaining: 0, err: sentinel}
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("random fails on key", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.deps.Read.Random = &limitRandom{remaining: idSize, err: sentinel}
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("sign fails", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.id.signErr = sentinel
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
		})

		t.Run("setPhase fails before append", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.states.writeErr = sentinel
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
			if env.shares.appendCalls != 0 {
				t.Fatalf("appendCalls = %d, want 0", env.shares.appendCalls)
			}
		})

		t.Run("append fails and rolls back phase", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, sentinel }
			if err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs"); !errors.Is(err, sentinel) {
				t.Fatalf("err = %v, want %v", err, sentinel)
			}
			if len(env.states.states) != 0 {
				t.Fatalf("states = %+v, want empty after rollback", env.states.states)
			}
		})

		t.Run("append fails and joins dropPhase error", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			dropErr := errors.New("drop failed")
			env.shares.appendFn = func(_ int, _ *domainshare.LogEntry) (bool, error) { return false, sentinel }
			env.states.writeErr = dropErr
			env.states.writeErrAt = 2
			err := NewCreateShare(env.deps.wire()).Execute(t.Context(), unitShareVault, "Docs")
			if !errors.Is(err, sentinel) || !errors.Is(err, dropErr) {
				t.Fatalf("err = %v, want joined %v and %v", err, sentinel, dropErr)
			}
		})
	})
}

func TestRewrapFolder_PaginationFilteringBatchingConflictsAndErrors(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("boom")
	shareID := []byte{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
	var shareKey [32]byte
	shareKey[0] = 0x7a

	makeRoot := func(remote []byte, folder string) domainshare.Root {
		return domainshare.Root{
			ID:      shareID,
			VaultID: remote,
			Folder:  folder,
			Epoch:   0,
			Keys:    domainshare.Keys{}.Add(0, shareKey),
			Version: 1,
		}
	}

	t.Run("paginates heads, skips ineligible revisions, opens epoch 1 key, and seals relative path", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		// Eligible file sealed under epoch 1 vault key.
		fileOK := []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
		revOK := env.makeStoredRevision(t, fileOK, "Docs/sub/note.md", 3, 1, env.vaultKey1)

		// Ineligible revisions: nil head, nil Revision, deleted, already shared, unverified, missing epoch key, bad meta, outside folder.
		revDeleted := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2}, "Docs/del.md", 1, 0, env.vaultKey0)
		revDeleted.Revision.IsDeleted = true

		revShared := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3}, "Docs/shared.md", 1, 0, env.vaultKey0)
		revShared.Revision.ShareRootID = shareID
		revShared.Revision.Signature = computeTestSig(env.acc.deviceKey, env.revFmt.GetRevisionMessage(revShared.Revision))
		sharedRevID := env.revFmt.GetRevisionID(revShared.Revision)
		revShared.ID = sharedRevID[:]

		revBadSig := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 4}, "Docs/badsig.md", 1, 0, env.vaultKey0)
		revBadSig.Revision.Signature = make([]byte, 64)

		revUnknownEpoch := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5}, "Docs/epoch9.md", 1, 9, env.vaultKey0)

		revBadMeta := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 6}, "Docs/badmeta.md", 1, 0, env.vaultKey0)
		revBadMeta.Revision.EncryptedMeta = []byte("corrupt")
		revBadMeta.Revision.Signature = computeTestSig(env.acc.deviceKey, env.revFmt.GetRevisionMessage(revBadMeta.Revision))
		badMetaID := env.revFmt.GetRevisionID(revBadMeta.Revision)
		revBadMeta.ID = badMetaID[:]

		revOutside := env.makeStoredRevision(t, []byte{10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 7}, "Elsewhere/note.md", 1, 0, env.vaultKey0)

		env.revs.pages = []note.RevisionPage{
			{Changes: []*note.StoredRevision{nil, {Revision: nil}, revDeleted, revShared, revBadSig}, NextSeq: 5, HasMore: true},
			{Changes: []*note.StoredRevision{revUnknownEpoch, revBadMeta, revOutside, revOK}, NextSeq: 9, HasMore: false},
		}

		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err != nil {
			t.Fatalf("RewrapFolder err = %v", err)
		}
		if !slices.Equal(env.revs.pageSinces, []uint64{0, 5}) {
			t.Errorf("pageSinces = %v, want [0 5]", env.revs.pageSinces)
		}
		if len(env.revs.batches) != 1 || len(env.revs.batches[0]) != 1 {
			t.Fatalf("batches = %+v, want 1 batch of 1", env.revs.batches)
		}
		got := env.revs.batches[0][0]
		if !bytes.Equal(got.FileID, fileOK) || got.FileVersion != 4 || !bytes.Equal(got.ParentID, revOK.ID) || !bytes.Equal(got.ShareRootID, shareID) {
			t.Errorf("got revision = %+v", got)
		}
		opened, err := domainshare.OpenMeta[note.Meta](shareKey, shareID, fileOK, 0, got.EncryptedMeta)
		if err != nil || opened.Path != "sub/note.md" {
			t.Errorf("opened share meta = (%+v, %v), want Path=sub/note.md", opened, err)
		}
	})

	t.Run("splits more than rewrapBatch revisions into multiple commits", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		changes := make([]*note.StoredRevision, rewrapBatch+5)
		for i := range changes {
			fid := []byte{20, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, byte(i >> 8), byte(i)}
			changes[i] = env.makeStoredRevision(t, fid, fmt.Sprintf("Docs/f-%d.md", i), 1, 0, env.vaultKey0)
		}
		env.revs.pages = []note.RevisionPage{{Changes: changes, HasMore: false}}

		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err != nil {
			t.Fatalf("RewrapFolder err = %v", err)
		}
		if len(env.revs.batches) != 2 || len(env.revs.batches[0]) != rewrapBatch || len(env.revs.batches[1]) != 5 {
			t.Fatalf("batch sizes = [%d, %d], want [%d, 5]", len(env.revs.batches[0]), len(env.revs.batches[1]), rewrapBatch)
		}
	})

	t.Run("resolves ParentMismatch conflicts by rebuilding, dropping deleted heads, and retrying", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		fKeep := []byte{30, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
		fRebuild := []byte{30, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2}
		fDrop := []byte{30, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3}

		revKeep := env.makeStoredRevision(t, fKeep, "Docs/keep.md", 1, 0, env.vaultKey0)
		revRebuildV1 := env.makeStoredRevision(t, fRebuild, "Docs/edit.md", 1, 0, env.vaultKey0)
		revRebuildV2 := env.makeStoredRevision(t, fRebuild, "Docs/edit.md", 2, 0, env.vaultKey0)
		revDropV1 := env.makeStoredRevision(t, fDrop, "Docs/gone.md", 1, 0, env.vaultKey0)
		revDropV2 := env.makeStoredRevision(t, fDrop, "Docs/gone.md", 2, 0, env.vaultKey0)
		revDropV2.Revision.IsDeleted = true

		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{revKeep, revRebuildV1, revDropV1}}}
		env.revs.commitFn = func(call int, batch []*note.Revision) (note.CommitResult, error) {
			if call == 1 {
				return note.CommitResult{
					IsCommitted: false,
					Conflicts: []note.RevisionConflict{
						{FileID: fRebuild, Kind: note.ConflictParentMismatch, Head: revRebuildV2},
						{FileID: fDrop, Kind: note.ConflictParentMismatch, Head: revDropV2},
					},
				}, nil
			}
			if len(batch) != 2 {
				t.Errorf("retry batch len = %d, want 2", len(batch))
			}
			return note.CommitResult{IsCommitted: true}, nil
		}

		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err != nil {
			t.Fatalf("RewrapFolder conflict retry err = %v", err)
		}
		if env.revs.commitCalls != 2 {
			t.Fatalf("commitCalls = %d, want 2", env.revs.commitCalls)
		}
		rebuilt := env.revs.batches[1][1]
		if !bytes.Equal(rebuilt.FileID, fRebuild) || rebuilt.FileVersion != 3 || !bytes.Equal(rebuilt.ParentID, revRebuildV2.ID) {
			t.Errorf("rebuilt = %+v, want FileVersion=3 ParentID=v2", rebuilt)
		}
	})

	t.Run("stops without retry when all conflicting files drop out", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		fDrop := []byte{31, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
		revV1 := env.makeStoredRevision(t, fDrop, "Docs/gone.md", 1, 0, env.vaultKey0)
		revV2 := env.makeStoredRevision(t, fDrop, "Docs/gone.md", 2, 0, env.vaultKey0)
		revV2.Revision.IsDeleted = true
		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{revV1}}}
		env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: fDrop, Kind: note.ConflictParentMismatch, Head: revV2}},
			}, nil
		}

		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err != nil {
			t.Fatalf("err = %v, want nil", err)
		}
		if env.revs.commitCalls != 1 {
			t.Fatalf("commitCalls = %d, want 1", env.revs.commitCalls)
		}
	})

	t.Run("returns ErrLogBusy after rewrapTries conflicts and an error for a non-parent conflict", func(t *testing.T) {
		t.Parallel()
		env := newShareEnv(t)
		fid := []byte{32, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
		rev := env.makeStoredRevision(t, fid, "Docs/a.md", 1, 0, env.vaultKey0)
		env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{rev}}}

		env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: fid, Kind: note.ConflictParentMismatch, Head: rev}},
			}, nil
		}
		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, domainshare.ErrLogBusy) {
			t.Fatalf("busy err = %v, want ErrLogBusy", err)
		}
		if env.revs.commitCalls != rewrapTries {
			t.Fatalf("commitCalls = %d, want %d", env.revs.commitCalls, rewrapTries)
		}

		env.revs.pageCalls = 0
		env.revs.commitCalls = 0
		env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
			return note.CommitResult{
				IsCommitted: false,
				Conflicts:   []note.RevisionConflict{{FileID: fid, Kind: note.ConflictPathTaken}},
			}, nil
		}
		if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); err == nil || errors.Is(err, domainshare.ErrLogBusy) {
			t.Fatalf("unknown conflict err = %v, want the error of a conflict with no answer", err)
		}
	})

	t.Run("propagates open, readHeads, build, commit, resolve, and setPhase errors", func(t *testing.T) {
		t.Parallel()
		t.Run("open ReadLink, bad hex, OpenKeys, getAuthors, second Identity, missing share key", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			root := makeRoot(env.remote, "Docs")

			env.links.readErr = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); !errors.Is(err, sentinel) {
				t.Fatalf("ReadLink err = %v", err)
			}
			env.links.readErr = nil

			env.links.link.RemoteVaultID = "zz-bad-hex"
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); err == nil {
				t.Fatalf("expected bad hex error")
			}
			env.links.link.RemoteVaultID = hex.EncodeToString(env.remote)

			env.crypto.openErr = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); !errors.Is(err, sentinel) {
				t.Fatalf("OpenKeys err = %v", err)
			}
			env.crypto.openErr = nil

			env.chain.err = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); !errors.Is(err, sentinel) {
				t.Fatalf("getAuthors err = %v", err)
			}
			env.chain.err = nil

			env.id.idCalls = 0
			env.id.idErr = sentinel
			env.id.idErrAt = 2
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, root); !errors.Is(err, sentinel) {
				t.Fatalf("second GetPublicIdentity err = %v", err)
			}
			env.id.idErr = nil
			env.id.idErrAt = 0

			rootNoKey := makeRoot(env.remote, "Docs")
			rootNoKey.Epoch = 5
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, rootNoKey); !errors.Is(err, domainshare.ErrNoKey) {
				t.Fatalf("missing key err = %v, want ErrNoKey", err)
			}
		})

		t.Run("readHeads GetPage and CheckPage errors", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			env.revs.getPageErr = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("GetPage err = %v", err)
			}

			env.revs.getPageErr = nil
			env.revs.pageCalls = 0
			env.revs.pages = []note.RevisionPage{{NextSeq: 0, HasMore: true}}
			env.revFmt.checkPageFn = func(_ int, _, _ uint64, _ bool) error { return note.ErrPageStuck }
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, note.ErrPageStuck) {
				t.Fatalf("CheckPage err = %v, want ErrPageStuck", err)
			}
		})

		t.Run("build SealMeta random error, SignAsDevice error, Commit error, resolve build error", func(t *testing.T) {
			t.Parallel()
			env := newShareEnv(t)
			fid := []byte{33, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
			rev := env.makeStoredRevision(t, fid, "Docs/a.md", 1, 0, env.vaultKey0)
			env.revs.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{rev}}}

			env.deps.Read.Random = &limitRandom{remaining: 0, err: sentinel}
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("SealMeta random err = %v", err)
			}
			env.deps.Read.Random = rand.Reader

			env.revs.pageCalls = 0
			env.id.signErr = sentinel
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("SignAsDevice err = %v", err)
			}
			env.id.signErr = nil

			env.revs.pageCalls = 0
			env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
				return note.CommitResult{}, sentinel
			}
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("Commit err = %v", err)
			}

			// Error during resolve -> r.build(at.Head) fails on Random.
			env.revs.pageCalls = 0
			env.deps.Read.Random = &limitRandom{remaining: 24, err: sentinel}
			env.revs.commitFn = func(_ int, _ []*note.Revision) (note.CommitResult, error) {
				return note.CommitResult{
					IsCommitted: false,
					Conflicts:   []note.RevisionConflict{{FileID: fid, Kind: note.ConflictParentMismatch, Head: rev}},
				}, nil
			}
			if err := NewRewrapFolder(env.deps.wire()).Execute(t.Context(), unitShareVault, makeRoot(env.remote, "Docs")); !errors.Is(err, sentinel) {
				t.Fatalf("resolve build err = %v, want %v", err, sentinel)
			}
		})
	})
}

type stubHealth struct{ items map[string]health.Item }

func (s *stubHealth) Report(_ context.Context, item health.Item) error {
	s.items[item.Key] = item
	return nil
}

func (s *stubHealth) Clear(_ context.Context, key string) error {
	delete(s.items, key)
	return nil
}
