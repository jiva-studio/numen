package receive

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const testPullVault domain.VaultID = "vault-received"

var (
	errFakePullBoom = errors.New("fake pull failure")
	errFakeTrash    = errors.New("fake trash failure")
)

type fakePerson struct {
	device identity.DeviceKey
	chain  identity.Chain
	root   identity.RecoveryKey
	keys   identity.AccountKeys
}

func newFakePerson(t *testing.T) fakePerson {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(root, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(root, device.Public(), "laptop", at)
	if err != nil {
		t.Fatal(err)
	}
	return fakePerson{device: device, chain: chain, root: root, keys: keys}
}

func fakePullSign(key, msg []byte) []byte {
	h1 := sha256.Sum256(bytes.Join([][]byte{key, msg}, []byte{0}))
	h2 := sha256.Sum256(bytes.Join([][]byte{msg, key}, []byte{1}))
	return append(h1[:], h2[:]...)
}

type fakeLogFormat struct {
	checkErr error
}

func (f *fakeLogFormat) CheckEntry(entry *domainshare.LogEntry) error {
	if f.checkErr != nil {
		return f.checkErr
	}
	if entry == nil {
		return errors.New("nil entry")
	}
	return nil
}

func (f *fakeLogFormat) GetEntryID(entry *domainshare.LogEntry) [32]byte {
	msg := f.GetEntryMessage(entry)
	return sha256.Sum256(append(msg, entry.Signature...))
}

func (f *fakeLogFormat) GetEntryMessage(entry *domainshare.LogEntry) []byte {
	var buf []byte
	buf = append(buf, entry.ShareRootID...)
	buf = append(buf, entry.VaultID...)
	buf = append(buf, entry.PrevHash...)
	buf = append(buf, entry.SubjectKey...)
	buf = append(buf, entry.AuthorKey...)
	buf = binary.BigEndian.AppendUint64(buf, entry.Version)
	buf = binary.BigEndian.AppendUint32(buf, entry.Epoch)
	buf = binary.BigEndian.AppendUint32(buf, uint32(entry.Kind))
	buf = append(buf, entry.ShareBody...)
	buf = append(buf, entry.PrevKeySeal...)
	return buf
}

func (f *fakeLogFormat) VerifySignature(key, signature, message []byte) bool {
	return len(signature) == 64 && bytes.Equal(signature, fakePullSign(key, message))
}

type fakeShareRevFormat struct {
	checkRevErr  error
	checkPageErr error
	checkPages   []int
	checkSinces  []uint64
	checkNexts   []uint64
}

func (f *fakeShareRevFormat) CheckShareRevision(change *note.SharedRevision) error {
	if f.checkRevErr != nil {
		return f.checkRevErr
	}
	if change == nil || change.Stored == nil || change.Stored.Revision == nil {
		return errors.New("nil shared revision")
	}
	return nil
}

func (f *fakeShareRevFormat) GetShareRevisionID(rev *note.Revision, metaHash [32]byte) [32]byte {
	msg := f.GetShareRevisionMessage(rev, metaHash)
	return sha256.Sum256(append(msg, rev.AuthorKey...))
}

func (f *fakeShareRevFormat) GetShareRevisionMessage(rev *note.Revision, metaHash [32]byte) []byte {
	var buf []byte
	buf = append(buf, rev.VaultID...)
	buf = append(buf, rev.FileID...)
	buf = append(buf, rev.BlobID...)
	buf = append(buf, rev.BlobHash...)
	buf = append(buf, rev.ShareRootID...)
	buf = append(buf, metaHash[:]...)
	buf = binary.BigEndian.AppendUint32(buf, rev.Epoch)
	buf = binary.BigEndian.AppendUint64(buf, rev.FileVersion)
	if rev.IsDeleted {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}
	return buf
}

func (f *fakeShareRevFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	f.checkPages = append(f.checkPages, pages)
	f.checkSinces = append(f.checkSinces, since)
	f.checkNexts = append(f.checkNexts, next)
	if f.checkPageErr != nil {
		return f.checkPageErr
	}
	if hasMore && next <= since {
		return note.ErrPageStuck
	}
	return nil
}

func (f *fakeShareRevFormat) VerifySignature(key, signature, message []byte) bool {
	return len(signature) == 64 && bytes.Equal(signature, fakePullSign(key, message))
}

type fakeShareReader struct {
	logEntries    []*domainshare.LogEntry
	logChain      []byte
	logSeal       *domainshare.ReaderSeal
	logErr        error
	logSinceCalls []uint64

	pages      []note.SharePage
	pageErr    error
	pageErrAt  int
	pageSinces []uint64
	pageCalls  int

	blobs     map[string][]byte
	blobErr   error
	blobErrBy map[string]error
	blobCalls int
}

func (f *fakeShareReader) GetLog(ctx context.Context, _ []byte, sinceVersion uint64) (domainshare.LogPage, error) {
	f.logSinceCalls = append(f.logSinceCalls, sinceVersion)
	if f.logErr != nil {
		return domainshare.LogPage{}, f.logErr
	}
	return domainshare.LogPage{Entries: f.logEntries, OwnerChain: f.logChain, Seal: f.logSeal}, nil
}

func (f *fakeShareReader) GetSharePage(ctx context.Context, _ []byte, sinceSeq uint64, _ uint32) (note.SharePage, error) {
	f.pageCalls++
	f.pageSinces = append(f.pageSinces, sinceSeq)
	if f.pageErr != nil && (f.pageErrAt == 0 || f.pageCalls == f.pageErrAt) {
		return note.SharePage{}, f.pageErr
	}
	idx := f.pageCalls - 1
	if idx < len(f.pages) {
		return f.pages[idx], nil
	}
	return note.SharePage{Changes: nil, NextSeq: sinceSeq, HasMore: false}, nil
}

func (f *fakeShareReader) GetShareBlob(ctx context.Context, _, blobID []byte) ([]byte, error) {
	f.blobCalls++
	key := hex.EncodeToString(blobID)
	if err, ok := f.blobErrBy[key]; ok {
		return nil, err
	}
	if f.blobErr != nil {
		return nil, f.blobErr
	}
	blob, ok := f.blobs[key]
	if !ok {
		return nil, errFakePullBoom
	}
	return blob, nil
}

type fakeBlobOpener struct {
	err error
}

func (f *fakeBlobOpener) Open(_ [32]byte, _ [16]byte, blob []byte) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return blob, nil
}

type fakeCrypto struct {
	openErr   error
	sealErr   error
	sealCalls int
	lastCtx   []byte
}

func (f *fakeCrypto) SealData(ctx context.Context, dataContext, plain []byte) ([]byte, error) {
	f.sealCalls++
	f.lastCtx = slices.Clone(dataContext)
	if f.sealErr != nil {
		return nil, f.sealErr
	}
	return slices.Clone(plain), nil
}

func (f *fakeCrypto) OpenData(ctx context.Context, dataContext, sealed []byte) ([]byte, error) {
	f.lastCtx = slices.Clone(dataContext)
	if f.openErr != nil {
		return nil, f.openErr
	}
	return slices.Clone(sealed), nil
}

type fakeBox struct {
	err error
}

func (f *fakeBox) OpenBox(ctx context.Context, _, sealed []byte) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return slices.Clone(sealed), nil
}

type fakeIdentity struct {
	pub session.Identity
	err error
}

func (f *fakeIdentity) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	if f.err != nil {
		return session.Identity{}, f.err
	}
	return f.pub, nil
}

func (f *fakeIdentity) SignAsDevice(ctx context.Context, _ []byte) ([]byte, error) {
	return nil, nil
}

type fakeFiles struct {
	data         map[string][]byte
	stats        map[string]domain.FileStat
	readErr      map[string]error
	createErr    map[string]error
	writeErr     map[string]error
	createCalls  []string
	writeCalls   []string
	lastBaseline domain.FileStat
}

func (f *fakeFiles) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if _, ok := f.data[path]; !ok {
		return domain.FileStat{}, host.ErrNotExist
	}
	return f.stats[path], nil
}

func (f *fakeFiles) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	if err, ok := f.readErr[path]; ok {
		return nil, domain.FileStat{}, err
	}
	content, ok := f.data[path]
	if !ok {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return slices.Clone(content), f.stats[path], nil
}

func (f *fakeFiles) Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error) {
	f.writeCalls = append(f.writeCalls, path)
	f.lastBaseline = baseline
	if err, ok := f.writeErr[path]; ok {
		return domain.FileStat{}, err
	}
	f.data[path] = slices.Clone(content)
	return f.stats[path], nil
}

func (f *fakeFiles) Create(ctx context.Context, path string, content []byte) error {
	f.createCalls = append(f.createCalls, path)
	if err, ok := f.createErr[path]; ok {
		return err
	}
	f.data[path] = slices.Clone(content)
	return nil
}

func (f *fakeFiles) ListFileChanges(ctx context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, nil
}

type fakeHost struct {
	files *fakeFiles
}

func (f *fakeHost) GetVaults(ctx context.Context) ([]domain.Vault, error) { return nil, nil }
func (f *fakeHost) GetFiles(_ domain.VaultID) ports.Files                 { return f.files }
func (f *fakeHost) GetAbsent(_ domain.VaultID) ports.Absent               { return nil }
func (f *fakeHost) GetTransfers(_ domain.VaultID) ports.Transfers         { return nil }
func (f *fakeHost) Store(_ domain.VaultID) ports.Store                    { return nil }

type fakeNotes struct {
	files    *fakeFiles
	err      error
	removals []host.NoteRemoval
	removed  []string
}

func (f *fakeNotes) EnsureIndexed(ctx context.Context) (host.IndexState, error) {
	return host.IndexState{}, nil
}

func (f *fakeNotes) RemoveNotes(ctx context.Context, paths []string) ([]host.NoteRemoval, error) {
	f.removed = append(f.removed, paths...)
	if f.err != nil {
		return nil, f.err
	}
	if len(f.removals) > 0 {
		return f.removals, nil
	}
	out := make([]host.NoteRemoval, len(paths))
	for i, p := range paths {
		delete(f.files.data, p)
		out[i] = host.NoteRemoval{Path: p}
	}
	return out, nil
}

type fakeNoteHost struct {
	notes *fakeNotes
}

func (f *fakeNoteHost) GetNotes(_ domain.VaultID) ports.Notes { return f.notes }

type fakeLinks struct {
	link        vaultlink.Link
	readErr     error
	updateErr   error
	updateErrAt int
	updateCalls int
}

func (f *fakeLinks) ReadLink(ctx context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	if f.readErr != nil {
		return vaultlink.Link{}, f.readErr
	}
	return f.link, nil
}

func (f *fakeLinks) WriteLink(ctx context.Context, _ domain.VaultID, link vaultlink.Link) error {
	f.link = link
	return nil
}

func (f *fakeLinks) UpdateLink(ctx context.Context, _ domain.VaultID, change func(*vaultlink.Link) error) error {
	f.updateCalls++
	if f.updateErr != nil && (f.updateErrAt == 0 || f.updateCalls == f.updateErrAt) {
		return f.updateErr
	}
	return change(&f.link)
}

type fakeRecords struct {
	records    []transfer.FileRecord
	readErr    error
	writeErr   error
	writeErrAt int
	writeCalls int
}

func (f *fakeRecords) ReadRecords(ctx context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	if f.readErr != nil {
		return nil, f.readErr
	}
	return slices.Clone(f.records), nil
}

func (f *fakeRecords) WriteRecords(ctx context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	f.writeCalls++
	if f.writeErr != nil && (f.writeErrAt == 0 || f.writeCalls == f.writeErrAt) {
		return f.writeErr
	}
	f.records = slices.Clone(records)
	return nil
}

type pullHarness struct {
	owner     fakePerson
	reader    fakePerson
	shareID   []byte
	vaultID   []byte
	epochKey0 [32]byte
	headEntry *domainshare.LogEntry
	logFormat *fakeLogFormat
	revFormat *fakeShareRevFormat
	shares    *fakeShareReader
	opener    *fakeBlobOpener
	crypto    *fakeCrypto
	box       *fakeBox
	identity  *fakeIdentity
	files     *fakeFiles
	notes     *fakeNotes
	links     *fakeLinks
	records   *fakeRecords
	uc        *PullShare
}

func newPullHarness(t *testing.T) *pullHarness {
	t.Helper()
	owner := newFakePerson(t)
	reader := newFakePerson(t)
	shareID := bytes.Repeat([]byte{0x11}, 16)
	vaultID := bytes.Repeat([]byte{0x22}, 16)
	var epochKey0 [32]byte
	for i := range epochKey0 {
		epochKey0[i] = byte(i + 1)
	}
	logFmt := &fakeLogFormat{}
	revFmt := &fakeShareRevFormat{}

	headEntry := &domainshare.LogEntry{
		ShareRootID: shareID,
		VaultID:     vaultID,
		Version:     2,
		Epoch:       0,
		Kind:        domainshare.LogAddReader,
		SubjectKey:  reader.chain.Root().Sign,
		AuthorKey:   owner.device.Public().Sign,
	}
	headEntry.Signature = fakePullSign(headEntry.AuthorKey, logFmt.GetEntryMessage(headEntry))
	headID := logFmt.GetEntryID(headEntry)

	keys := domainshare.Keys{{Epoch: 0, Key: epochKey0[:]}}
	encodedKeys, err := keys.Encode()
	if err != nil {
		t.Fatal(err)
	}

	files := &fakeFiles{
		data:      map[string][]byte{},
		stats:     map[string]domain.FileStat{},
		readErr:   map[string]error{},
		createErr: map[string]error{},
		writeErr:  map[string]error{},
	}
	notes := &fakeNotes{files: files}
	shares := &fakeShareReader{
		logEntries: []*domainshare.LogEntry{headEntry},
		logChain:   owner.chain.Bytes(),
		blobs:      map[string][]byte{},
		blobErrBy:  map[string]error{},
	}
	opener := &fakeBlobOpener{}
	crypto := &fakeCrypto{}
	box := &fakeBox{}
	ident := &fakeIdentity{
		pub: session.Identity{
			DeviceSignKey: reader.device.Public().Sign,
			Chain:         reader.chain.Bytes(),
		},
	}
	links := &fakeLinks{
		link: vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID:   hex.EncodeToString(shareID),
				OwnerRoot:     owner.chain.Root().Sign,
				OwnerChain:    owner.chain.Bytes(),
				SealedKeys:    encodedKeys,
				ServerVersion: 2,
				HeadID:        headID[:],
				VaultID:       vaultID,
				Epoch:         0,
				Name:          "Food",
			},
		},
	}
	records := &fakeRecords{}

	uc := NewPullShare(Deps{
		Shares:         shares,
		ShareFormat:    logFmt,
		RevisionFormat: revFmt,
		Opener:         opener,
		Crypto:         crypto,
		Box:            box,
		Identity:       ident,
		Host:           &fakeHost{files: files},
		Notes:          &fakeNoteHost{notes: notes},
		Links:          links,
		Records:        records,
	})
	return &pullHarness{
		owner:     owner,
		reader:    reader,
		shareID:   shareID,
		vaultID:   vaultID,
		epochKey0: epochKey0,
		headEntry: headEntry,
		logFormat: logFmt,
		revFormat: revFmt,
		shares:    shares,
		opener:    opener,
		crypto:    crypto,
		box:       box,
		identity:  ident,
		files:     files,
		notes:     notes,
		links:     links,
		records:   records,
		uc:        uc,
	}
}

func (h *pullHarness) makeShareChange(t *testing.T, seq uint64, fileID, blobID []byte, path string, plain []byte, version uint64, epoch uint32, epochKey [32]byte) *note.SharedRevision {
	t.Helper()
	var fileKey [32]byte
	for i := range fileKey {
		fileKey[i] = byte(0x50 + i)
	}
	meta := note.Meta{
		Path: path,
		Size: int64(len(plain)),
		Hash: note.Hash(plain),
		Key:  fileKey[:],
		Kind: note.KindMarkdown,
	}
	encMeta, err := domainshare.SealMeta(rand.Reader, epochKey, h.shareID, fileID, epoch, meta)
	if err != nil {
		t.Fatal(err)
	}
	metaHash := domainshare.GetMetaHash(encMeta)
	blobSum := sha256.Sum256(plain)
	h.shares.blobs[hex.EncodeToString(blobID)] = slices.Clone(plain)

	rev := &note.Revision{
		VaultID:       h.vaultID,
		FileID:        fileID,
		BlobID:        blobID,
		BlobHash:      blobSum[:],
		BlobSize:      uint64(len(plain)),
		EncryptedMeta: encMeta,
		ShareRootID:   h.shareID,
		Epoch:         epoch,
		AuthorKey:     h.owner.device.Public().Sign,
		FileVersion:   version,
	}
	rev.Signature = fakePullSign(rev.AuthorKey, h.revFormat.GetShareRevisionMessage(rev, metaHash))
	revID := h.revFormat.GetShareRevisionID(rev, metaHash)
	return &note.SharedRevision{
		Stored:   &note.StoredRevision{Revision: rev, ID: revID[:], Seq: seq},
		MetaHash: metaHash[:],
		HasLeft:  false,
	}
}

func (h *pullHarness) makeRemovalChange(seq uint64, fileID []byte, version uint64, hasLeft bool) *note.SharedRevision {
	metaHash := sha256.Sum256(nil)
	shareRootID := h.shareID
	if hasLeft {
		shareRootID = nil
	}
	rev := &note.Revision{
		VaultID:     h.vaultID,
		FileID:      fileID,
		ShareRootID: shareRootID,
		IsDeleted:   !hasLeft,
		Epoch:       0,
		AuthorKey:   h.owner.device.Public().Sign,
		FileVersion: version,
	}
	rev.Signature = fakePullSign(rev.AuthorKey, h.revFormat.GetShareRevisionMessage(rev, metaHash))
	revID := h.revFormat.GetShareRevisionID(rev, metaHash)
	return &note.SharedRevision{
		Stored:   &note.StoredRevision{Revision: rev, ID: revID[:], Seq: seq},
		MetaHash: metaHash[:],
		HasLeft:  hasLeft,
	}
}

func (h *pullHarness) makeLogEntry(prev *domainshare.LogEntry, kind domainshare.LogKind, epoch uint32, subjectKey []byte, key *[32]byte, shareBody []byte) *domainshare.LogEntry {
	prevID := h.logFormat.GetEntryID(prev)
	entry := &domainshare.LogEntry{
		ShareRootID: h.shareID,
		VaultID:     h.vaultID,
		PrevHash:    prevID[:],
		SubjectKey:  subjectKey,
		AuthorKey:   h.owner.device.Public().Sign,
		Version:     prev.Version + 1,
		Epoch:       epoch,
		Kind:        kind,
		ShareBody:   shareBody,
	}
	if key != nil {
		commitment := domainshare.GetKeyCommitment(*key, h.shareID, epoch)
		entry.KeyCommitment = commitment[:]
	}
	entry.Signature = fakePullSign(entry.AuthorKey, h.logFormat.GetEntryMessage(entry))
	return entry
}

func TestGetStatus_CopiesTimeAndConflictCount(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.November, 23, 14, 30, 0, 0, time.UTC)

	empty := getStatus(restore.PullResult{}, now)
	if !empty.LastSyncedAt.Equal(now) || empty.ConflictCount != 0 {
		t.Fatalf("empty status = %+v, want time %v and 0 conflicts", empty, now)
	}

	withConflicts := getStatus(restore.PullResult{Conflicts: []string{"a.md", "b.md"}}, now)
	if !withConflicts.LastSyncedAt.Equal(now) || withConflicts.ConflictCount != 2 {
		t.Fatalf("status = %+v, want time %v and 2 conflicts", withConflicts, now)
	}
}

func TestPullShare_RejectsUnreceivedEndedAndLinkErrors(t *testing.T) {
	t.Parallel()

	t.Run("read link error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.readErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("not connected link", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.readErr = vaultlink.ErrNotConnected
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errNotReceived) {
			t.Fatalf("err = %v, want %v", err, errNotReceived)
		}
	})

	t.Run("own vault link", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Kind = vaultlink.KindOwn
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errNotReceived) {
			t.Fatalf("err = %v, want %v", err, errNotReceived)
		}
	})

	t.Run("nil received record", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Received = nil
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errNotReceived) {
			t.Fatalf("err = %v, want %v", err, errNotReceived)
		}
	})

	t.Run("already ended share", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Received.IsEnded = true
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrEnded) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrEnded)
		}
	})
}

func TestPullShare_PrepareErrors(t *testing.T) {
	t.Parallel()

	t.Run("invalid share root hex", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Received.ShareRootID = "not-hex!"
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil || !strings.Contains(err.Error(), "read the share id") {
			t.Fatalf("err = %v, want share id decode error", err)
		}
	})

	t.Run("open sealed keys error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.crypto.openErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("corrupt share keys json", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.Received.SealedKeys = []byte("{bad-json")
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil {
			t.Fatal("expected error for corrupt share keys JSON")
		}
	})

	t.Run("identity lookup error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.identity.err = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("invalid own chain", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.identity.pub.Chain = []byte("invalid-chain")
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil {
			t.Fatal("expected error for invalid own chain")
		}
	})

	t.Run("read records error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.records.readErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})
}

func TestPullShare_FollowLogBranches(t *testing.T) {
	t.Parallel()

	t.Run("bad head id length", func(t *testing.T) {
		t.Parallel()
		for _, length := range []int{0, 31, 33} {
			h := newPullHarness(t)
			h.links.link.Received.HeadID = bytes.Repeat([]byte{1}, length)
			_, err := h.uc.Execute(t.Context(), testPullVault)
			if !errors.Is(err, errBadHead) {
				t.Fatalf("len %d: err = %v, want %v", length, err, errBadHead)
			}
		}
	})

	t.Run("get log passes version minus one and propagates error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.shares.logErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
		if len(h.shares.logSinceCalls) != 1 || h.shares.logSinceCalls[0] != 1 {
			t.Fatalf("logSinceCalls = %v, want [1]", h.shares.logSinceCalls)
		}
	})

	t.Run("log rollback detected by ListEntriesAfter", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.shares.logEntries = nil
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrRolledBack) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrRolledBack)
		}
	})

	t.Run("shorter owner chain refused", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		extraDevice, err := identity.NewDeviceKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
		longer, err := h.owner.chain.AppendDevice(h.owner.device, extraDevice.Public(), "phone", at)
		if err != nil {
			t.Fatal(err)
		}
		h.links.link.Received.OwnerChain = longer.Bytes()
		h.shares.logChain = h.owner.chain.Bytes()

		_, err = h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errChainRolledBack) {
			t.Fatalf("err = %v, want %v", err, errChainRolledBack)
		}
	})

	t.Run("different owner root rejected by NewAuthors", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		stranger := newFakePerson(t)
		h.shares.logChain = stranger.chain.Bytes()
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil {
			t.Fatal("expected error for untrusted owner chain")
		}
	})

	t.Run("follower error on damaged log entry", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		badEntry := &domainshare.LogEntry{
			ShareRootID: h.shareID,
			Version:     3,
			Epoch:       0,
			Kind:        domainshare.LogUpdate,
			AuthorKey:   h.owner.device.Public().Sign,
			Signature:   bytes.Repeat([]byte{9}, 64),
		}
		h.shares.logEntries = []*domainshare.LogEntry{h.headEntry, badEntry}
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrDamagedLog) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrDamagedLog)
		}
	})

	t.Run("rotate entry seals new keys and updates name and epoch", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		var epochKey1 [32]byte
		for i := range epochKey1 {
			epochKey1[i] = byte(0x80 + i)
		}
		sealPlain := append(binary.BigEndian.AppendUint32(nil, 1), epochKey1[:]...)
		body, err := domainshare.SealBody(rand.Reader, epochKey1, h.shareID, 1, domainshare.Body{Name: "Renamed"})
		if err != nil {
			t.Fatal(err)
		}
		rotate := h.makeLogEntry(
			h.headEntry,
			domainshare.LogRotate,
			1,
			nil,
			&epochKey1,
			body,
		)
		h.shares.logEntries = []*domainshare.LogEntry{h.headEntry, rotate}
		h.shares.logSeal = &domainshare.ReaderSeal{Epoch: 1, Sealed: sealPlain}

		_, err = h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if h.crypto.sealCalls != 1 {
			t.Fatalf("sealCalls = %d, want 1", h.crypto.sealCalls)
		}
		if h.links.link.Received.Epoch != 1 || h.links.link.Received.Name != "Renamed" || h.links.link.Received.ServerVersion != 3 {
			t.Fatalf("link.Received = %+v, want epoch 1, name Renamed, version 3", h.links.link.Received)
		}
		parsedKeys, err := domainshare.ParseKeys(h.links.link.Received.SealedKeys)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := parsedKeys.Get(1); !ok || got != epochKey1 {
			t.Fatalf("epoch 1 key not persisted: ok=%v", ok)
		}
	})

	t.Run("rotate entry sealKeys error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		var epochKey1 [32]byte
		sealPlain := append(binary.BigEndian.AppendUint32(nil, 1), epochKey1[:]...)
		rotate := h.makeLogEntry(
			h.headEntry,
			domainshare.LogRotate,
			1,
			nil,
			&epochKey1,
			nil,
		)
		h.shares.logEntries = []*domainshare.LogEntry{h.headEntry, rotate}
		h.shares.logSeal = &domainshare.ReaderSeal{Epoch: 1, Sealed: sealPlain}
		h.crypto.sealErr = errFakePullBoom

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("no new keys skips sealData", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if h.crypto.sealCalls != 0 {
			t.Fatalf("sealCalls = %d, want 0", h.crypto.sealCalls)
		}
	})

	t.Run("followLog writeLink error stops before pages", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.updateErr = errFakePullBoom
		h.links.updateErrAt = 1
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
		if h.shares.pageCalls != 0 {
			t.Fatalf("pageCalls = %d, want 0", h.shares.pageCalls)
		}
	})

	t.Run("close log entry ends share and skips pages", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		closeEntry := h.makeLogEntry(h.headEntry, domainshare.LogClose, 0, nil, nil, nil)
		h.shares.logEntries = []*domainshare.LogEntry{h.headEntry, closeEntry}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrEnded) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrEnded)
		}
		if !h.links.link.Received.IsEnded {
			t.Fatal("expected IsEnded to be persisted as true")
		}
		if h.shares.pageCalls != 0 {
			t.Fatalf("pageCalls = %d, want 0", h.shares.pageCalls)
		}
	})

	t.Run("server EndedError marks link ended and formats version", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.shares.pageErr = domainshare.EndedError{Version: 7}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrEnded) || !strings.Contains(err.Error(), "7") {
			t.Fatalf("err = %v, want ErrEnded at version 7", err)
		}
		if !h.links.link.Received.IsEnded {
			t.Fatal("expected IsEnded to be true")
		}
	})

	t.Run("server EndedError propagates writeLink failure", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.shares.pageErr = domainshare.EndedError{Version: 7}
		h.links.updateErr = errFakePullBoom
		h.links.updateErrAt = 2

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})
}

func TestRefuseShorterChain_DirectCases(t *testing.T) {
	t.Parallel()
	owner := newFakePerson(t)
	stranger := newFakePerson(t)

	if err := refuseShorterChain(nil, owner.chain.Bytes()); err != nil {
		t.Fatalf("empty stored chain: err = %v, want nil", err)
	}
	if err := refuseShorterChain([]byte("bad"), owner.chain.Bytes()); err == nil {
		t.Fatal("expected parse error for invalid stored chain")
	}
	if err := refuseShorterChain(owner.chain.Bytes(), []byte("bad")); err == nil {
		t.Fatal("expected parse error for invalid served chain")
	}
	if err := refuseShorterChain(owner.chain.Bytes(), owner.chain.Bytes()); err != nil {
		t.Fatalf("equal chains: err = %v, want nil", err)
	}

	extraDevice, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	longer, err := owner.chain.AppendDevice(owner.device, extraDevice.Public(), "phone", at)
	if err != nil {
		t.Fatal(err)
	}
	if err := refuseShorterChain(owner.chain.Bytes(), longer.Bytes()); err != nil {
		t.Fatalf("longer served chain: err = %v, want nil", err)
	}
	if err := refuseShorterChain(longer.Bytes(), owner.chain.Bytes()); !errors.Is(err, errChainRolledBack) {
		t.Fatalf("shorter prefix served chain: err = %v, want %v", err, errChainRolledBack)
	}
	if err := refuseShorterChain(longer.Bytes(), stranger.chain.Bytes()); err != nil {
		t.Fatalf("shorter unrelated chain: err = %v, want nil", err)
	}
}

func TestPullShare_PaginationAndCheckPage(t *testing.T) {
	t.Parallel()

	t.Run("multi page advances cursor and applies both pages", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.ServerSeq = 5
		c1 := h.makeShareChange(t, 6, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{0xa1}, 16), "First.md", []byte("one"), 1, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 10, bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{0xa2}, 16), "Second.md", []byte("two"), 1, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{
			{Changes: []*note.SharedRevision{c1}, NextSeq: 6, HasMore: true},
			{Changes: []*note.SharedRevision{c2}, NextSeq: 10, HasMore: false},
		}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Applied, []string{"First.md", "Second.md"}) {
			t.Fatalf("Applied = %v, want [First.md Second.md]", res.Applied)
		}
		if !slices.Equal(h.shares.pageSinces, []uint64{5, 6}) {
			t.Fatalf("pageSinces = %v, want [5 6]", h.shares.pageSinces)
		}
		if !slices.Equal(h.revFormat.checkPages, []int{1}) || !slices.Equal(h.revFormat.checkSinces, []uint64{5}) || !slices.Equal(h.revFormat.checkNexts, []uint64{6}) {
			t.Fatalf("CheckPage calls = (%v, %v, %v), want ([1], [5], [6])", h.revFormat.checkPages, h.revFormat.checkSinces, h.revFormat.checkNexts)
		}
		if h.links.link.ServerSeq != 10 {
			t.Fatalf("ServerSeq = %d, want 10", h.links.link.ServerSeq)
		}
	})

	t.Run("checkPage error stops pagination", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.ServerSeq = 5
		h.shares.pages = []note.SharePage{
			{Changes: nil, NextSeq: 5, HasMore: true},
		}
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, note.ErrPageStuck) {
			t.Fatalf("err = %v, want %v", err, note.ErrPageStuck)
		}
	})

	t.Run("save writeRecords error propagates", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.records.writeErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("rate limited stops page and holds seq minus one", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		b1 := bytes.Repeat([]byte{0xb1}, 16)
		b2 := bytes.Repeat([]byte{0xb2}, 16)
		c1 := h.makeShareChange(t, 10, bytes.Repeat([]byte{1}, 16), b1, "A.md", []byte("a"), 1, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 11, bytes.Repeat([]byte{2}, 16), b2, "B.md", []byte("b"), 1, 0, h.epochKey0)
		h.shares.blobErrBy[hex.EncodeToString(b2)] = domainshare.RateLimitedError{RetryAfter: 5 * time.Second}
		h.shares.pages = []note.SharePage{
			{Changes: []*note.SharedRevision{c1, c2}, NextSeq: 20, HasMore: true},
		}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Applied, []string{"A.md"}) {
			t.Fatalf("Applied = %v, want [A.md]", res.Applied)
		}
		if h.links.link.ServerSeq != 10 {
			t.Fatalf("ServerSeq = %d, want 10 (held at 11-1)", h.links.link.ServerSeq)
		}
		if h.shares.pageCalls != 1 {
			t.Fatalf("pageCalls = %d, want 1", h.shares.pageCalls)
		}
	})
}

func TestPullShare_VerificationAndRollbackChecks(t *testing.T) {
	t.Parallel()

	t.Run("unverified revisions counted and skipped", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		stranger := newFakePerson(t)

		// 1. Bad meta hash length.
		cBadMetaLen := h.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h.epochKey0)
		cBadMetaLen.MetaHash = []byte{1, 2, 3}

		// 2. Meta hash mismatch when HasLeft is false.
		cMetaMismatch := h.makeShareChange(t, 2, bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{2}, 16), "B.md", []byte("b"), 1, 0, h.epochKey0)
		cMetaMismatch.MetaHash = bytes.Repeat([]byte{0xff}, 32)

		// 3. Wrong signature length.
		cShortSig := h.makeShareChange(t, 3, bytes.Repeat([]byte{3}, 16), bytes.Repeat([]byte{3}, 16), "C.md", []byte("c"), 1, 0, h.epochKey0)
		cShortSig.Stored.Revision.Signature = []byte{1, 2, 3}

		// 4. Wrong stored ID.
		cWrongID := h.makeShareChange(t, 4, bytes.Repeat([]byte{4}, 16), bytes.Repeat([]byte{4}, 16), "D.md", []byte("d"), 1, 0, h.epochKey0)
		cWrongID.Stored.ID = bytes.Repeat([]byte{0xee}, 32)

		// 5. Untrusted author.
		cUntrusted := h.makeShareChange(t, 5, bytes.Repeat([]byte{5}, 16), bytes.Repeat([]byte{5}, 16), "E.md", []byte("e"), 1, 0, h.epochKey0)
		cUntrusted.Stored.Revision.AuthorKey = stranger.device.Public().Sign
		mh5 := [32]byte(cUntrusted.MetaHash)
		cUntrusted.Stored.Revision.Signature = fakePullSign(cUntrusted.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cUntrusted.Stored.Revision, mh5))
		id5 := h.revFormat.GetShareRevisionID(cUntrusted.Stored.Revision, mh5)
		cUntrusted.Stored.ID = id5[:]

		// 6. Wrong vault ID.
		cWrongVault := h.makeShareChange(t, 6, bytes.Repeat([]byte{6}, 16), bytes.Repeat([]byte{6}, 16), "F.md", []byte("f"), 1, 0, h.epochKey0)
		cWrongVault.Stored.Revision.VaultID = bytes.Repeat([]byte{0x99}, 16)
		mh6 := [32]byte(cWrongVault.MetaHash)
		cWrongVault.Stored.Revision.Signature = fakePullSign(cWrongVault.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cWrongVault.Stored.Revision, mh6))
		id6 := h.revFormat.GetShareRevisionID(cWrongVault.Stored.Revision, mh6)
		cWrongVault.Stored.ID = id6[:]

		// 7. Invalid signature bytes.
		cBadSig := h.makeShareChange(t, 7, bytes.Repeat([]byte{7}, 16), bytes.Repeat([]byte{7}, 16), "G.md", []byte("g"), 1, 0, h.epochKey0)
		cBadSig.Stored.Revision.Signature[0] ^= 0xff

		// 8. Membership mismatch: HasLeft false with other ShareRootID.
		cWrongShare := h.makeShareChange(t, 8, bytes.Repeat([]byte{8}, 16), bytes.Repeat([]byte{8}, 16), "H.md", []byte("h"), 1, 0, h.epochKey0)
		cWrongShare.Stored.Revision.ShareRootID = bytes.Repeat([]byte{0x77}, 16)
		mh8 := [32]byte(cWrongShare.MetaHash)
		cWrongShare.Stored.Revision.Signature = fakePullSign(cWrongShare.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cWrongShare.Stored.Revision, mh8))
		id8 := h.revFormat.GetShareRevisionID(cWrongShare.Stored.Revision, mh8)
		cWrongShare.Stored.ID = id8[:]

		// 9. Membership mismatch: HasLeft true with matching ShareRootID.
		cLeftOfShare := h.makeRemovalChange(9, bytes.Repeat([]byte{9}, 16), 1, true)
		cLeftOfShare.Stored.Revision.ShareRootID = h.shareID
		mh9 := [32]byte(cLeftOfShare.MetaHash)
		cLeftOfShare.Stored.Revision.Signature = fakePullSign(cLeftOfShare.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cLeftOfShare.Stored.Revision, mh9))
		id9 := h.revFormat.GetShareRevisionID(cLeftOfShare.Stored.Revision, mh9)
		cLeftOfShare.Stored.ID = id9[:]

		// 10. CheckShareRevision error (nil change).
		var cNil *note.SharedRevision

		h.shares.pages = []note.SharePage{
			{
				Changes: []*note.SharedRevision{
					cBadMetaLen, cMetaMismatch, cShortSig, cWrongID, cUntrusted,
					cWrongVault, cBadSig, cWrongShare, cLeftOfShare, cNil,
				},
				NextSeq: 10,
			},
		}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Unverified != 10 {
			t.Fatalf("Unverified = %d, want 10", res.Unverified)
		}
		if len(res.Applied) != 0 {
			t.Fatalf("Applied = %v, want empty", res.Applied)
		}
	})

	t.Run("epoch above share log returns ErrRolledBack", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		cFuture := h.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "Future.md", []byte("x"), 1, 1, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{cFuture}, NextSeq: 1}}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrRolledBack) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrRolledBack)
		}
	})

	t.Run("regressed file version returns ErrRolledBack", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		fileID := bytes.Repeat([]byte{1}, 16)
		h.links.link.Received.RecordRevision(fileID, bytes.Repeat([]byte{0xaa}, 32), 3)
		cOld := h.makeShareChange(t, 1, fileID, bytes.Repeat([]byte{1}, 16), "Old.md", []byte("x"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{cOld}, NextSeq: 1}}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrRolledBack) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrRolledBack)
		}
	})

	t.Run("same version with different revision id returns ErrRolledBack", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		fileID := bytes.Repeat([]byte{1}, 16)
		h.links.link.Received.RecordRevision(fileID, bytes.Repeat([]byte{0xbb}, 32), 3)
		cOther := h.makeShareChange(t, 1, fileID, bytes.Repeat([]byte{1}, 16), "Other.md", []byte("x"), 3, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{cOther}, NextSeq: 1}}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrRolledBack) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrRolledBack)
		}
	})
}

func TestPullShare_OpenMetaRejections(t *testing.T) {
	t.Parallel()

	makeCustomMetaChange := func(t *testing.T, h *pullHarness, seq uint64, fileID []byte, encMeta []byte, epoch uint32) *note.SharedRevision {
		t.Helper()
		metaHash := domainshare.GetMetaHash(encMeta)
		rev := &note.Revision{
			VaultID:       h.vaultID,
			FileID:        fileID,
			BlobID:        bytes.Repeat([]byte{byte(seq)}, 16),
			BlobHash:      bytes.Repeat([]byte{1}, 32),
			EncryptedMeta: encMeta,
			ShareRootID:   h.shareID,
			Epoch:         epoch,
			AuthorKey:     h.owner.device.Public().Sign,
			FileVersion:   1,
		}
		rev.Signature = fakePullSign(rev.AuthorKey, h.revFormat.GetShareRevisionMessage(rev, metaHash))
		revID := h.revFormat.GetShareRevisionID(rev, metaHash)
		return &note.SharedRevision{
			Stored:   &note.StoredRevision{Revision: rev, ID: revID[:], Seq: seq},
			MetaHash: metaHash[:],
		}
	}

	h := newPullHarness(t)
	held, err := domainshare.Keys{}.Add(0, h.epochKey0).Add(2, [32]byte{0x77}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	h.links.link.Received.SealedKeys, h.links.link.Received.Epoch = held, 2

	// 1. Unknown epoch key (epoch 1 not in keys).
	cUnknownEpoch := makeCustomMetaChange(t, h, 1, bytes.Repeat([]byte{1}, 16), []byte("sealed"), 1)

	// 2. Corrupt encrypted meta under known epoch 0.
	cCorruptMeta := makeCustomMetaChange(t, h, 2, bytes.Repeat([]byte{2}, 16), []byte("not-valid-aead"), 0)

	// 3. Meta with wrong key length.
	encShortKey, err := domainshare.SealMeta(rand.Reader, h.epochKey0, h.shareID, bytes.Repeat([]byte{3}, 16), 0, note.Meta{
		Path: "Short.md", Hash: note.Hash([]byte("a")), Key: []byte{1, 2, 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	cShortKey := makeCustomMetaChange(t, h, 3, bytes.Repeat([]byte{3}, 16), encShortKey, 0)

	// 4. Meta with invalid path (fails NormalizePath).
	encBadNorm, err := domainshare.SealMeta(rand.Reader, h.epochKey0, h.shareID, bytes.Repeat([]byte{4}, 16), 0, note.Meta{
		Path: "../escape.md", Hash: note.Hash([]byte("a")), Key: bytes.Repeat([]byte{4}, 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	cBadNorm := makeCustomMetaChange(t, h, 4, bytes.Repeat([]byte{4}, 16), encBadNorm, 0)

	// 5. Meta with non-syncable path (passes NormalizePath, fails CheckRemotePath).
	encBadRemote, err := domainshare.SealMeta(rand.Reader, h.epochKey0, h.shareID, bytes.Repeat([]byte{5}, 16), 0, note.Meta{
		Path: ".numen/internal.md", Hash: note.Hash([]byte("a")), Key: bytes.Repeat([]byte{5}, 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	cBadRemote := makeCustomMetaChange(t, h, 5, bytes.Repeat([]byte{5}, 16), encBadRemote, 0)

	h.shares.pages = []note.SharePage{
		{Changes: []*note.SharedRevision{cUnknownEpoch, cCorruptMeta, cShortKey, cBadNorm, cBadRemote}, NextSeq: 5},
	}

	res, err := h.uc.Execute(t.Context(), testPullVault)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Unverified != 5 {
		t.Fatalf("Unverified = %d, want 5", res.Unverified)
	}
}

func TestPullShare_PlaceAdoptDownloadConflictAndRetire(t *testing.T) {
	t.Parallel()

	t.Run("download creates absent file and updates existing matching base", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		f2 := bytes.Repeat([]byte{2}, 16)
		oldContent := []byte("v1")
		h.files.data["Existing.md"] = oldContent
		wantStat := domain.FileStat{Size: 2, ModTime: time.Date(2026, time.November, 20, 0, 0, 0, 0, time.UTC)}
		h.files.stats["Existing.md"] = wantStat
		h.records.records = []transfer.FileRecord{newPulledRecord(f2, "Existing.md", note.Hash(oldContent), bytes.Repeat([]byte{0x10}, 32))}

		c1 := h.makeShareChange(t, 1, f1, bytes.Repeat([]byte{0xc1}, 16), "New.md", []byte("hello"), 1, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 2, f2, bytes.Repeat([]byte{0xc2}, 16), "Existing.md", []byte("v2"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1, c2}, NextSeq: 2}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Applied, []string{"New.md", "Existing.md"}) {
			t.Fatalf("Applied = %v, want [New.md Existing.md]", res.Applied)
		}
		if !slices.Equal(h.files.createCalls, []string{"New.md"}) || !slices.Equal(h.files.writeCalls, []string{"Existing.md"}) {
			t.Fatalf("create=%v write=%v", h.files.createCalls, h.files.writeCalls)
		}
		if h.files.lastBaseline != wantStat {
			t.Fatalf("baseline = %+v, want %+v", h.files.lastBaseline, wantStat)
		}
		if string(h.files.data["New.md"]) != "hello" || string(h.files.data["Existing.md"]) != "v2" {
			t.Fatalf("files = %q / %q", h.files.data["New.md"], h.files.data["Existing.md"])
		}
	})

	t.Run("adopt records head without downloading and retires clean previous path", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		oldBody := []byte("old-body")
		newBody := []byte("same-body")
		h.files.data["OldName.md"] = oldBody
		h.files.data["NewName.md"] = newBody
		h.records.records = []transfer.FileRecord{newPulledRecord(f1, "OldName.md", note.Hash(oldBody), bytes.Repeat([]byte{0x01}, 32))}

		c := h.makeShareChange(t, 3, f1, bytes.Repeat([]byte{0xc3}, 16), "NewName.md", newBody, 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 3}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if h.shares.blobCalls != 0 {
			t.Fatalf("blobCalls = %d, want 0 for Adopt", h.shares.blobCalls)
		}
		if len(res.Applied) != 0 || len(res.Conflicts) != 0 {
			t.Fatalf("res = %+v, want empty applied and conflicts", res)
		}
		if !slices.Equal(h.notes.removed, []string{"OldName.md"}) {
			t.Fatalf("removed = %v, want [OldName.md]", h.notes.removed)
		}
		if len(h.records.records) != 1 || h.records.records[0].Path != "NewName.md" {
			t.Fatalf("records = %+v, want path NewName.md", h.records.records)
		}
	})

	t.Run("retire conflicts when previous path was edited locally", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.files.data["OldName.md"] = []byte("locally-edited")
		h.records.records = []transfer.FileRecord{newPulledRecord(f1, "OldName.md", note.Hash([]byte("original")), bytes.Repeat([]byte{0x01}, 32))}

		c := h.makeShareChange(t, 8, f1, bytes.Repeat([]byte{0xc4}, 16), "NewName.md", []byte("remote-new"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 12}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"OldName.md"}) {
			t.Fatalf("Conflicts = %v, want [OldName.md]", res.Conflicts)
		}
		if len(h.notes.removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.removed)
		}
		if h.links.link.ServerSeq != 7 {
			t.Fatalf("ServerSeq = %d, want 7 (held at 8-1)", h.links.link.ServerSeq)
		}
	})

	t.Run("retire succeeds when previous path is already absent and propagates read error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.records.records = []transfer.FileRecord{newPulledRecord(f1, "Gone.md", note.Hash([]byte("orig")), bytes.Repeat([]byte{0x01}, 32))}

		c := h.makeShareChange(t, 4, f1, bytes.Repeat([]byte{0xc5}, 16), "Moved.md", []byte("moved"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 4}}

		if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(h.notes.removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.removed)
		}

		h2 := newPullHarness(t)
		h2.records.records = []transfer.FileRecord{newPulledRecord(f1, "ErrPrev.md", note.Hash([]byte("orig")), bytes.Repeat([]byte{0x01}, 32))}
		h2.files.readErr["ErrPrev.md"] = errFakePullBoom
		c2 := h2.makeShareChange(t, 4, f1, bytes.Repeat([]byte{0xc6}, 16), "Moved.md", []byte("moved"), 2, 0, h2.epochKey0)
		h2.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c2}, NextSeq: 4}}
		if _, err := h2.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("conflict deduplicates path and holds minimum seq", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		f2 := bytes.Repeat([]byte{2}, 16)
		h.files.data["Clash.md"] = []byte("local-edit")
		h.files.data["Other.md"] = []byte("other-local-edit")

		c1 := h.makeShareChange(t, 10, f1, bytes.Repeat([]byte{0xd1}, 16), "Clash.md", []byte("remote1"), 1, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 6, f2, bytes.Repeat([]byte{0xd2}, 16), "Other.md", []byte("remote2"), 1, 0, h.epochKey0)
		c3 := h.makeShareChange(t, 12, f1, bytes.Repeat([]byte{0xd3}, 16), "Clash.md", []byte("remote3"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1, c2, c3}, NextSeq: 20}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"Clash.md", "Other.md"}) {
			t.Fatalf("Conflicts = %v, want [Clash.md Other.md]", res.Conflicts)
		}
		if h.links.link.ServerSeq != 5 {
			t.Fatalf("ServerSeq = %d, want 5 (min held seq 6-1)", h.links.link.ServerSeq)
		}
	})

	t.Run("stale write and already exists create become conflicts", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		f2 := bytes.Repeat([]byte{2}, 16)
		h.files.data["Stale.md"] = []byte("base")
		h.records.records = []transfer.FileRecord{newPulledRecord(f1, "Stale.md", note.Hash([]byte("base")), bytes.Repeat([]byte{1}, 32))}
		h.files.writeErr["Stale.md"] = host.ErrStale
		h.files.createErr["Race.md"] = host.ErrAlreadyExists

		c1 := h.makeShareChange(t, 4, f1, bytes.Repeat([]byte{0xe1}, 16), "Stale.md", []byte("new1"), 2, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 5, f2, bytes.Repeat([]byte{0xe2}, 16), "Race.md", []byte("new2"), 1, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1, c2}, NextSeq: 10}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"Stale.md", "Race.md"}) {
			t.Fatalf("Conflicts = %v, want [Stale.md Race.md]", res.Conflicts)
		}
		if h.links.link.ServerSeq != 3 {
			t.Fatalf("ServerSeq = %d, want 3", h.links.link.ServerSeq)
		}
	})

	t.Run("download error paths propagate", func(t *testing.T) {
		t.Parallel()

		// Read local error.
		h1 := newPullHarness(t)
		h1.files.readErr["A.md"] = errFakePullBoom
		c1 := h1.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h1.epochKey0)
		h1.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1}, NextSeq: 1}}
		if _, err := h1.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("readLocal err = %v, want %v", err, errFakePullBoom)
		}

		// GetShareBlob error.
		h2 := newPullHarness(t)
		c2 := h2.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h2.epochKey0)
		h2.shares.blobErr = errFakePullBoom
		h2.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c2}, NextSeq: 1}}
		if _, err := h2.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("blobErr = %v, want %v", err, errFakePullBoom)
		}

		// Corrupt blob from opener.
		h3 := newPullHarness(t)
		c3 := h3.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h3.epochKey0)
		h3.opener.err = errFakePullBoom
		h3.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c3}, NextSeq: 1}}
		if _, err := h3.uc.Execute(t.Context(), testPullVault); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("opener err = %v, want %v", err, note.ErrCorruptBlob)
		}

		// Create error (non-ErrAlreadyExists).
		h4 := newPullHarness(t)
		c4 := h4.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h4.epochKey0)
		h4.files.createErr["A.md"] = errFakePullBoom
		h4.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c4}, NextSeq: 1}}
		if _, err := h4.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("create err = %v, want %v", err, errFakePullBoom)
		}

		// WriteRecords error during download.
		h5 := newPullHarness(t)
		c5 := h5.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h5.epochKey0)
		h5.records.writeErr = errFakePullBoom
		h5.records.writeErrAt = 1
		h5.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c5}, NextSeq: 1}}
		if _, err := h5.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("writeRecords err = %v, want %v", err, errFakePullBoom)
		}
	})
}

func TestPullShare_RemoveAndMoveToTrash(t *testing.T) {
	t.Parallel()

	t.Run("unknown file id is a no-op", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		c := h.makeRemovalChange(1, bytes.Repeat([]byte{9}, 16), 1, false)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 1}}

		if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(h.notes.removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.removed)
		}
	})

	t.Run("known file matching base is trashed and record deleted for IsDeleted and HasLeft", func(t *testing.T) {
		t.Parallel()
		for _, hasLeft := range []bool{false, true} {
			h := newPullHarness(t)
			f1 := bytes.Repeat([]byte{1}, 16)
			body := []byte("clean")
			h.files.data["Bye.md"] = body
			h.records.records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}

			c := h.makeRemovalChange(2, f1, 2, hasLeft)
			h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 2}}

			if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
				t.Fatalf("hasLeft=%v: unexpected error: %v", hasLeft, err)
			}
			if !slices.Equal(h.notes.removed, []string{"Bye.md"}) {
				t.Fatalf("hasLeft=%v: removed = %v, want [Bye.md]", hasLeft, h.notes.removed)
			}
			if len(h.records.records) != 0 {
				t.Fatalf("hasLeft=%v: records = %+v, want empty", hasLeft, h.records.records)
			}
		}
	})

	t.Run("already absent local file drops record without calling RemoveNotes", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.records.records = []transfer.FileRecord{newPulledRecord(f1, "Missing.md", note.Hash([]byte("old")), bytes.Repeat([]byte{1}, 32))}
		c := h.makeRemovalChange(2, f1, 2, false)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 2}}

		if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(h.notes.removed) != 0 || len(h.records.records) != 0 {
			t.Fatalf("removed=%v records=%+v", h.notes.removed, h.records.records)
		}
	})

	t.Run("locally modified file conflicts and keeps record", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.files.data["Edited.md"] = []byte("edited")
		h.records.records = []transfer.FileRecord{newPulledRecord(f1, "Edited.md", note.Hash([]byte("base")), bytes.Repeat([]byte{1}, 32))}
		c := h.makeRemovalChange(5, f1, 2, false)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 9}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"Edited.md"}) {
			t.Fatalf("Conflicts = %v, want [Edited.md]", res.Conflicts)
		}
		if len(h.notes.removed) != 0 || len(h.records.records) != 1 {
			t.Fatalf("removed=%v records=%d", h.notes.removed, len(h.records.records))
		}
		if h.links.link.ServerSeq != 4 {
			t.Fatalf("ServerSeq = %d, want 4", h.links.link.ServerSeq)
		}
	})

	t.Run("remove propagates readLocal, RemoveNotes, and per-item errors while ignoring ErrNotExist", func(t *testing.T) {
		t.Parallel()
		f1 := bytes.Repeat([]byte{1}, 16)
		body := []byte("clean")

		// readLocal error.
		h1 := newPullHarness(t)
		h1.files.readErr["Bye.md"] = errFakePullBoom
		h1.records.records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h1.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h1.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h1.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("readLocal err = %v, want %v", err, errFakePullBoom)
		}

		// RemoveNotes top-level error.
		h2 := newPullHarness(t)
		h2.files.data["Bye.md"] = body
		h2.notes.err = errFakeTrash
		h2.records.records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h2.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h2.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h2.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakeTrash) {
			t.Fatalf("RemoveNotes err = %v, want %v", err, errFakeTrash)
		}

		// Per-item removal error (non-ErrNotExist).
		h3 := newPullHarness(t)
		h3.files.data["Bye.md"] = body
		h3.notes.removals = []host.NoteRemoval{{Path: "Bye.md", Err: errFakeTrash}}
		h3.records.records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h3.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h3.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h3.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakeTrash) {
			t.Fatalf("item err = %v, want %v", err, errFakeTrash)
		}

		// Per-item ErrNotExist is ignored and record is removed.
		h4 := newPullHarness(t)
		h4.files.data["Bye.md"] = body
		h4.notes.removals = []host.NoteRemoval{{Path: "Bye.md", Err: host.ErrNotExist}}
		h4.records.records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h4.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h4.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h4.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("ErrNotExist item: err = %v, want nil", err)
		}
		if len(h4.records.records) != 0 {
			t.Fatalf("records = %+v, want empty", h4.records.records)
		}
	})
}
