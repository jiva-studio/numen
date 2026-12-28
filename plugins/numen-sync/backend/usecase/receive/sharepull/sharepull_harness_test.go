package sharepull

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

const testPullVault domain.VaultID = "vault-received"

var (
	errFakePullBoom = errors.New("fake pull failure")
	errFakeTrash    = errors.New("fake trash failure")
)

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

func (f *fakeShareReader) GetShareBlob(ctx context.Context, _, blobID []byte, _ int64) ([]byte, error) {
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

type fakeHost struct {
	files *receivetest.Files
}

func (f *fakeHost) GetVaults(ctx context.Context) ([]domain.Vault, error) { return nil, nil }
func (f *fakeHost) GetFiles(_ domain.VaultID) ports.Files                 { return f.files }
func (f *fakeHost) GetAbsent(_ domain.VaultID) ports.Absent               { return nil }
func (f *fakeHost) GetTransfers(_ domain.VaultID) ports.Transfers         { return nil }
func (f *fakeHost) Store(_ domain.VaultID) ports.Store                    { return nil }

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

type pullHarness struct {
	owner     receivetest.Person
	reader    receivetest.Person
	shareID   []byte
	vaultID   []byte
	epochKey0 [32]byte
	headEntry *domainshare.LogEntry
	logFormat *receivetest.LogFormat
	revFormat *receivetest.ShareRevisionFormat
	shares    *fakeShareReader
	opener    *receivetest.BlobOpener
	crypto    *receivetest.Crypto
	box       *receivetest.Box
	identity  *receivetest.Identity
	files     *receivetest.Files
	notes     *receivetest.Notes
	links     *fakeLinks
	records   *receivetest.Records
	uc        *PullShare
}

func newPullHarness(t *testing.T) *pullHarness {
	t.Helper()
	owner := receivetest.NewPerson(t)
	reader := receivetest.NewPerson(t)
	shareID := bytes.Repeat([]byte{0x11}, 16)
	vaultID := bytes.Repeat([]byte{0x22}, 16)
	var epochKey0 [32]byte
	for i := range epochKey0 {
		epochKey0[i] = byte(i + 1)
	}
	logFmt := &receivetest.LogFormat{}
	revFmt := &receivetest.ShareRevisionFormat{}

	headEntry := &domainshare.LogEntry{
		ShareRootID: shareID,
		VaultID:     vaultID,
		Version:     2,
		Epoch:       0,
		Kind:        domainshare.LogAddReader,
		SubjectKey:  reader.Chain.Root().Sign,
		AuthorKey:   owner.Device.Public().Sign,
	}
	headEntry.Signature = receivetest.Sign(headEntry.AuthorKey, logFmt.GetEntryMessage(headEntry))
	headID := logFmt.GetEntryID(headEntry)

	keys := domainshare.Keys{{Epoch: 0, Key: epochKey0[:]}}
	encodedKeys, err := syncformat.New().EncodeKeys(keys)
	if err != nil {
		t.Fatal(err)
	}

	files := &receivetest.Files{
		Data:      map[string][]byte{},
		Stats:     map[string]domain.FileStat{},
		ReadErr:   map[string]error{},
		CreateErr: map[string]error{},
		WriteErr:  map[string]error{},
	}
	notes := &receivetest.Notes{Files: files}
	shares := &fakeShareReader{
		logEntries: []*domainshare.LogEntry{headEntry},
		logChain:   owner.Chain.Bytes(),
		blobs:      map[string][]byte{},
		blobErrBy:  map[string]error{},
	}
	opener := &receivetest.BlobOpener{}
	crypto := &receivetest.Crypto{}
	box := &receivetest.Box{}
	ident := &receivetest.Identity{
		Pub: session.Identity{
			DeviceSignKey: reader.Device.Public().Sign,
			Chain:         reader.Chain.Bytes(),
		},
	}
	links := &fakeLinks{
		link: vaultlink.Link{
			Kind: vaultlink.KindReceived,
			Received: &vaultlink.ShareRecord{
				ShareRootID:   hex.EncodeToString(shareID),
				OwnerRoot:     owner.Chain.Root().Sign,
				OwnerChain:    owner.Chain.Bytes(),
				SealedKeys:    encodedKeys,
				ServerVersion: 2,
				HeadID:        headID[:],
				VaultID:       vaultID,
				Epoch:         0,
				Name:          "Food",
			},
		},
	}
	records := &receivetest.Records{}

	runs := shareRuns{host: &fakeHost{files: files}, notes: &receivetest.NoteHost{Notes: notes}, shares: shares, opener: opener, records: records, format: revFmt}
	uc := NewPullShare(Deps{
		Shares: shares, ShareFormat: logFmt, RevisionFormat: revFmt, Crypto: crypto, Box: box, Codec: syncformat.New(), Identity: ident, Links: links, Records: records, Runs: runs,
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
	encMeta, err := syncformat.New().SealShareMeta(rand.Reader, epochKey, h.shareID, fileID, epoch, meta)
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
		AuthorKey:     h.owner.Device.Public().Sign,
		FileVersion:   version,
	}
	rev.Signature = receivetest.Sign(rev.AuthorKey, h.revFormat.GetShareRevisionMessage(rev, metaHash))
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
		shareRootID, metaHash = nil, sha256.Sum256([]byte("sealed meta"))
	}
	rev := &note.Revision{
		VaultID:     h.vaultID,
		FileID:      fileID,
		ShareRootID: shareRootID,
		IsDeleted:   !hasLeft,
		Epoch:       0,
		AuthorKey:   h.owner.Device.Public().Sign,
		FileVersion: version,
	}
	rev.Signature = receivetest.Sign(rev.AuthorKey, h.revFormat.GetShareRevisionMessage(rev, metaHash))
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
		AuthorKey:   h.owner.Device.Public().Sign,
		Version:     prev.Version + 1,
		Epoch:       epoch,
		Kind:        kind,
		ShareBody:   shareBody,
	}
	if key != nil {
		commitment := domainshare.GetKeyCommitment(*key, h.shareID, epoch)
		entry.KeyCommitment = commitment[:]
	}
	entry.Signature = receivetest.Sign(entry.AuthorKey, h.logFormat.GetEntryMessage(entry))
	return entry
}
