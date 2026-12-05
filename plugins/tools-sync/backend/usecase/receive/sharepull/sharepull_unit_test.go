package sharepull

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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/receivetest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareapply"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareverify"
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
	encodedKeys, err := keys.Encode()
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
		Shares: shares, ShareFormat: logFmt, RevisionFormat: revFmt, Crypto: crypto, Box: box, Identity: ident, Links: links, Records: records, Runs: runs,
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
		shareRootID = nil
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
		h.crypto.OpenErr = errFakePullBoom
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
		h.identity.Err = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("invalid own chain", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.identity.Pub.Chain = []byte("invalid-chain")
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if err == nil {
			t.Fatal("expected error for invalid own chain")
		}
	})

	t.Run("read records error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.records.ReadErr = errFakePullBoom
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
		longer, err := h.owner.Chain.AppendDevice(h.owner.Device, extraDevice.Public(), "phone", at)
		if err != nil {
			t.Fatal(err)
		}
		h.links.link.Received.OwnerChain = longer.Bytes()
		h.shares.logChain = h.owner.Chain.Bytes()

		_, err = h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, trust.ErrChainRolledBack) {
			t.Fatalf("err = %v, want %v", err, trust.ErrChainRolledBack)
		}
	})

	t.Run("different owner root rejected by NewAuthors", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		stranger := receivetest.NewPerson(t)
		h.shares.logChain = stranger.Chain.Bytes()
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
			AuthorKey:   h.owner.Device.Public().Sign,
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
		if h.crypto.SealCalls != 1 {
			t.Fatalf("sealCalls = %d, want 1", h.crypto.SealCalls)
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
		h.crypto.SealErr = errFakePullBoom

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
		if h.crypto.SealCalls != 0 {
			t.Fatalf("sealCalls = %d, want 0", h.crypto.SealCalls)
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
		if !slices.Equal(h.revFormat.CheckPages, []int{1}) || !slices.Equal(h.revFormat.CheckSinces, []uint64{5}) || !slices.Equal(h.revFormat.CheckNexts, []uint64{6}) {
			t.Fatalf("CheckPage calls = (%v, %v, %v), want ([1], [5], [6])", h.revFormat.CheckPages, h.revFormat.CheckSinces, h.revFormat.CheckNexts)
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
		h.records.WriteErr = errFakePullBoom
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
		stranger := receivetest.NewPerson(t)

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
		cUntrusted.Stored.Revision.AuthorKey = stranger.Device.Public().Sign
		mh5 := [32]byte(cUntrusted.MetaHash)
		cUntrusted.Stored.Revision.Signature = receivetest.Sign(cUntrusted.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cUntrusted.Stored.Revision, mh5))
		id5 := h.revFormat.GetShareRevisionID(cUntrusted.Stored.Revision, mh5)
		cUntrusted.Stored.ID = id5[:]

		// 6. Wrong vault ID.
		cWrongVault := h.makeShareChange(t, 6, bytes.Repeat([]byte{6}, 16), bytes.Repeat([]byte{6}, 16), "F.md", []byte("f"), 1, 0, h.epochKey0)
		cWrongVault.Stored.Revision.VaultID = bytes.Repeat([]byte{0x99}, 16)
		mh6 := [32]byte(cWrongVault.MetaHash)
		cWrongVault.Stored.Revision.Signature = receivetest.Sign(cWrongVault.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cWrongVault.Stored.Revision, mh6))
		id6 := h.revFormat.GetShareRevisionID(cWrongVault.Stored.Revision, mh6)
		cWrongVault.Stored.ID = id6[:]

		// 7. Invalid signature bytes.
		cBadSig := h.makeShareChange(t, 7, bytes.Repeat([]byte{7}, 16), bytes.Repeat([]byte{7}, 16), "G.md", []byte("g"), 1, 0, h.epochKey0)
		cBadSig.Stored.Revision.Signature[0] ^= 0xff

		// 8. Membership mismatch: HasLeft false with other ShareRootID.
		cWrongShare := h.makeShareChange(t, 8, bytes.Repeat([]byte{8}, 16), bytes.Repeat([]byte{8}, 16), "H.md", []byte("h"), 1, 0, h.epochKey0)
		cWrongShare.Stored.Revision.ShareRootID = bytes.Repeat([]byte{0x77}, 16)
		mh8 := [32]byte(cWrongShare.MetaHash)
		cWrongShare.Stored.Revision.Signature = receivetest.Sign(cWrongShare.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cWrongShare.Stored.Revision, mh8))
		id8 := h.revFormat.GetShareRevisionID(cWrongShare.Stored.Revision, mh8)
		cWrongShare.Stored.ID = id8[:]

		// 9. Membership mismatch: HasLeft true with matching ShareRootID.
		cLeftOfShare := h.makeRemovalChange(9, bytes.Repeat([]byte{9}, 16), 1, true)
		cLeftOfShare.Stored.Revision.ShareRootID = h.shareID
		mh9 := [32]byte(cLeftOfShare.MetaHash)
		cLeftOfShare.Stored.Revision.Signature = receivetest.Sign(cLeftOfShare.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cLeftOfShare.Stored.Revision, mh9))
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
			AuthorKey:     h.owner.Device.Public().Sign,
			FileVersion:   1,
		}
		rev.Signature = receivetest.Sign(rev.AuthorKey, h.revFormat.GetShareRevisionMessage(rev, metaHash))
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
		h.files.Data["Existing.md"] = oldContent
		wantStat := domain.FileStat{Size: 2, ModTime: time.Date(2026, time.November, 20, 0, 0, 0, 0, time.UTC)}
		h.files.Stats["Existing.md"] = wantStat
		h.records.Records = []transfer.FileRecord{newPulledRecord(f2, "Existing.md", note.Hash(oldContent), bytes.Repeat([]byte{0x10}, 32))}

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
		if !slices.Equal(h.files.CreateCalls, []string{"New.md"}) || !slices.Equal(h.files.WriteCalls, []string{"Existing.md"}) {
			t.Fatalf("create=%v write=%v", h.files.CreateCalls, h.files.WriteCalls)
		}
		if h.files.LastBaseline != wantStat {
			t.Fatalf("baseline = %+v, want %+v", h.files.LastBaseline, wantStat)
		}
		if string(h.files.Data["New.md"]) != "hello" || string(h.files.Data["Existing.md"]) != "v2" {
			t.Fatalf("files = %q / %q", h.files.Data["New.md"], h.files.Data["Existing.md"])
		}
	})

	t.Run("adopt records head without downloading and retires clean previous path", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		oldBody := []byte("old-body")
		newBody := []byte("same-body")
		h.files.Data["OldName.md"] = oldBody
		h.files.Data["NewName.md"] = newBody
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "OldName.md", note.Hash(oldBody), bytes.Repeat([]byte{0x01}, 32))}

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
		if !slices.Equal(h.notes.Removed, []string{"OldName.md"}) {
			t.Fatalf("removed = %v, want [OldName.md]", h.notes.Removed)
		}
		if len(h.records.Records) != 1 || h.records.Records[0].Path != "NewName.md" {
			t.Fatalf("records = %+v, want path NewName.md", h.records.Records)
		}
	})

	t.Run("retire conflicts when previous path was edited locally", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.files.Data["OldName.md"] = []byte("locally-edited")
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "OldName.md", note.Hash([]byte("original")), bytes.Repeat([]byte{0x01}, 32))}

		c := h.makeShareChange(t, 8, f1, bytes.Repeat([]byte{0xc4}, 16), "NewName.md", []byte("remote-new"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 12}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"OldName.md"}) {
			t.Fatalf("Conflicts = %v, want [OldName.md]", res.Conflicts)
		}
		if len(h.notes.Removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.Removed)
		}
		if h.links.link.ServerSeq != 7 {
			t.Fatalf("ServerSeq = %d, want 7 (held at 8-1)", h.links.link.ServerSeq)
		}
	})

	t.Run("retire succeeds when previous path is already absent and propagates read error", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Gone.md", note.Hash([]byte("orig")), bytes.Repeat([]byte{0x01}, 32))}

		c := h.makeShareChange(t, 4, f1, bytes.Repeat([]byte{0xc5}, 16), "Moved.md", []byte("moved"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 4}}

		if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(h.notes.Removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.Removed)
		}

		h2 := newPullHarness(t)
		h2.records.Records = []transfer.FileRecord{newPulledRecord(f1, "ErrPrev.md", note.Hash([]byte("orig")), bytes.Repeat([]byte{0x01}, 32))}
		h2.files.ReadErr["ErrPrev.md"] = errFakePullBoom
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
		h.files.Data["Clash.md"] = []byte("local-edit")
		h.files.Data["Other.md"] = []byte("other-local-edit")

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
		h.files.Data["Stale.md"] = []byte("base")
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Stale.md", note.Hash([]byte("base")), bytes.Repeat([]byte{1}, 32))}
		h.files.WriteErr["Stale.md"] = host.ErrStale
		h.files.CreateErr["Race.md"] = host.ErrAlreadyExists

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
		h1.files.ReadErr["A.md"] = errFakePullBoom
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
		h3.opener.Err = errFakePullBoom
		h3.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c3}, NextSeq: 1}}
		if _, err := h3.uc.Execute(t.Context(), testPullVault); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("opener err = %v, want %v", err, note.ErrCorruptBlob)
		}

		// Create error (non-ErrAlreadyExists).
		h4 := newPullHarness(t)
		c4 := h4.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h4.epochKey0)
		h4.files.CreateErr["A.md"] = errFakePullBoom
		h4.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c4}, NextSeq: 1}}
		if _, err := h4.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("create err = %v, want %v", err, errFakePullBoom)
		}

		// WriteRecords error during download.
		h5 := newPullHarness(t)
		c5 := h5.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h5.epochKey0)
		h5.records.WriteErr = errFakePullBoom
		h5.records.WriteErrAt = 1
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
		if len(h.notes.Removed) != 0 {
			t.Fatalf("removed = %v, want empty", h.notes.Removed)
		}
	})

	t.Run("known file matching base is trashed and record deleted for IsDeleted and HasLeft", func(t *testing.T) {
		t.Parallel()
		for _, hasLeft := range []bool{false, true} {
			h := newPullHarness(t)
			f1 := bytes.Repeat([]byte{1}, 16)
			body := []byte("clean")
			h.files.Data["Bye.md"] = body
			h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}

			c := h.makeRemovalChange(2, f1, 2, hasLeft)
			h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 2}}

			if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
				t.Fatalf("hasLeft=%v: unexpected error: %v", hasLeft, err)
			}
			if !slices.Equal(h.notes.Removed, []string{"Bye.md"}) {
				t.Fatalf("hasLeft=%v: removed = %v, want [Bye.md]", hasLeft, h.notes.Removed)
			}
			if len(h.records.Records) != 0 {
				t.Fatalf("hasLeft=%v: records = %+v, want empty", hasLeft, h.records.Records)
			}
		}
	})

	t.Run("already absent local file drops record without calling RemoveNotes", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Missing.md", note.Hash([]byte("old")), bytes.Repeat([]byte{1}, 32))}
		c := h.makeRemovalChange(2, f1, 2, false)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 2}}

		if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(h.notes.Removed) != 0 || len(h.records.Records) != 0 {
			t.Fatalf("removed=%v records=%+v", h.notes.Removed, h.records.Records)
		}
	})

	t.Run("locally modified file conflicts and keeps record", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		f1 := bytes.Repeat([]byte{1}, 16)
		h.files.Data["Edited.md"] = []byte("edited")
		h.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Edited.md", note.Hash([]byte("base")), bytes.Repeat([]byte{1}, 32))}
		c := h.makeRemovalChange(5, f1, 2, false)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c}, NextSeq: 9}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Conflicts, []string{"Edited.md"}) {
			t.Fatalf("Conflicts = %v, want [Edited.md]", res.Conflicts)
		}
		if len(h.notes.Removed) != 0 || len(h.records.Records) != 1 {
			t.Fatalf("removed=%v records=%d", h.notes.Removed, len(h.records.Records))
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
		h1.files.ReadErr["Bye.md"] = errFakePullBoom
		h1.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h1.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h1.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h1.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakePullBoom) {
			t.Fatalf("readLocal err = %v, want %v", err, errFakePullBoom)
		}

		// RemoveNotes top-level error.
		h2 := newPullHarness(t)
		h2.files.Data["Bye.md"] = body
		h2.notes.Err = errFakeTrash
		h2.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h2.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h2.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h2.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakeTrash) {
			t.Fatalf("RemoveNotes err = %v, want %v", err, errFakeTrash)
		}

		// Per-item removal error (non-ErrNotExist).
		h3 := newPullHarness(t)
		h3.files.Data["Bye.md"] = body
		h3.notes.Removals = []host.NoteRemoval{{Path: "Bye.md", Err: errFakeTrash}}
		h3.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h3.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h3.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h3.uc.Execute(t.Context(), testPullVault); !errors.Is(err, errFakeTrash) {
			t.Fatalf("item err = %v, want %v", err, errFakeTrash)
		}

		// Per-item ErrNotExist is ignored and record is removed.
		h4 := newPullHarness(t)
		h4.files.Data["Bye.md"] = body
		h4.notes.Removals = []host.NoteRemoval{{Path: "Bye.md", Err: host.ErrNotExist}}
		h4.records.Records = []transfer.FileRecord{newPulledRecord(f1, "Bye.md", note.Hash(body), bytes.Repeat([]byte{1}, 32))}
		h4.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{h4.makeRemovalChange(1, f1, 2, false)}, NextSeq: 1}}
		if _, err := h4.uc.Execute(t.Context(), testPullVault); err != nil {
			t.Fatalf("ErrNotExist item: err = %v, want nil", err)
		}
		if len(h4.records.Records) != 0 {
			t.Fatalf("records = %+v, want empty", h4.records.Records)
		}
	})
}

func newPulledRecord(fileID []byte, path, baseHash string, headRev []byte) transfer.FileRecord {
	record := transfer.NewEmptyRecord()
	record.FileID, record.Path, record.BaseHash, record.HeadRev = fileID, path, baseHash, headRev
	return record
}

// shareRuns builds the applier of each pull of a received share over the fakes, the way the backend builds it.
type shareRuns struct {
	host    ports.Host
	notes   ports.NoteHost
	shares  ports.ShareReader
	opener  ports.BlobOpener
	records ports.Records
	format  note.ShareRevisionFormat
}

func (r shareRuns) Build(state RunState) Applier {
	verifier := shareverify.NewVerifier(r.format, shareverify.Share{
		RootID: state.ShareRootID, VaultID: state.Received.VaultID, Epoch: state.Received.Epoch, Authors: state.Authors, Keys: state.Keys,
	})
	return shareapply.NewApplier(
		shareapply.Deps{Files: r.host.GetFiles(state.VaultID), Notes: r.notes, Blobs: r.shares, Opener: r.opener, Records: r.records},
		shareapply.Target{VaultID: state.VaultID, ShareRootID: state.ShareRootID, Received: state.Received}, verifier, state.Records, state.Progress,
	)
}
