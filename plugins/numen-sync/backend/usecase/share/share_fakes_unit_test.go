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
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share/readshares"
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
	listCalls     int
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
	s.listCalls++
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
	rows    []domainshare.OwnedShare
	reads   int
	writes  int
	readErr error
}

func (s *stubOwnedShares) ReadOwnedShares(context.Context) ([]domainshare.OwnedShare, error) {
	s.reads++
	if s.readErr != nil {
		return nil, s.readErr
	}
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
	locker    *passLocker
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
	locker := &passLocker{}
	deps := unitSources{
		Read: readshares.Deps{
			OwnedShares: owned,
			Shares:      shares,
			ShareFormat: shareFmt,
			Crypto:      crypto,
			Identity:    id,
			Links:       links,
			States:      states,
			Positions:   syncformat.New(),
			Codec:       syncformat.New(),
			Random:      rand.Reader,
		},
		ReaderChains:   shares,
		RevisionFormat: revFmt,
		Revisions:      revs,
		Chain:          chain,
		Health:         reported,
		Clock:          fixedClock{now: time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)},
		Locker:         locker,
	}
	return &shareEnv{
		acc: acc, remote: remote, vaultKey0: vk0, vaultKey1: vk1,
		shares: shares, shareFmt: shareFmt, revFmt: revFmt, revs: revs,
		chain: chain, crypto: crypto, id: id, links: links, states: states, owned: owned, health: reported, locker: locker, deps: deps,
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
	rawBody, err := syncformat.New().EncodeOwnerBody(body)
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
	sealed, err := syncformat.New().SealVaultMeta(rand.Reader, vaultKey, e.remote, fileID, note.Meta{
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

// passLocker stands for the vault lock a pass holds: LockVault runs finish, the end of the pass that had the vault, then
// hands the vault over.
type passLocker struct {
	finish func()
	isHeld bool
}

func (l *passLocker) LockVault(context.Context, domain.VaultID) (func(), error) {
	if l.finish != nil {
		l.finish()
		l.finish = nil
	}
	l.isHeld = true
	return func() { l.isHeld = false }, nil
}

func (l *passLocker) LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error) {
	unlock, err := l.LockVault(ctx, id)
	return ctx, unlock, err
}

func (l *passLocker) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	return l.LockVault(ctx, id)
}

func (l *passLocker) IsLocked(domain.VaultID) bool { return l.isHeld }
