package cloud

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

type stubShareClient struct {
	appendResp      *syncv1.AppendShareLogEntryResponse
	appendErr       error
	appendedEntry   *syncv1.ShareLogEntry
	appendedSeals   []*syncv1.ShareSeal
	appendedRevokes uint64

	summaries []*syncv1.ShareSummary
	listErr   error

	logResp         *syncv1.GetShareLogResponse
	logErr          error
	logID           []byte
	logSinceVersion uint64

	changesResp  *syncv1.GetShareChangesResponse
	changesErr   error
	changesID    []byte
	changesSince uint64
	changesLimit uint32

	blobDownloads []*syncv1.BlobDownload
	blobUrlsErr   error
	blobUrlsID    []byte
	blobUrlsIDs   [][]byte

	readerChains    []*syncv1.ShareReaderChain
	readerChainsErr error
}

func (s *stubShareClient) AppendShareLog(_ context.Context, request *syncv1.AppendShareLogEntryRequest) (*syncv1.AppendShareLogEntryResponse, error) {
	s.appendedEntry, s.appendedSeals, s.appendedRevokes = request.GetEntry(), request.GetSeals(), request.GetReaderRevokes()
	return s.appendResp, s.appendErr
}

func (s *stubShareClient) ListShares(context.Context) ([]*syncv1.ShareSummary, error) {
	return s.summaries, s.listErr
}

func (s *stubShareClient) GetShareLog(_ context.Context, id []byte, sinceVersion uint64) (*syncv1.GetShareLogResponse, error) {
	s.logID = append([]byte(nil), id...)
	s.logSinceVersion = sinceVersion
	return s.logResp, s.logErr
}

func (s *stubShareClient) GetShareChanges(_ context.Context, id []byte, sinceSeq uint64, limit uint32) (*syncv1.GetShareChangesResponse, error) {
	s.changesID = append([]byte(nil), id...)
	s.changesSince = sinceSeq
	s.changesLimit = limit
	return s.changesResp, s.changesErr
}

func (s *stubShareClient) GetShareBlobUrls(_ context.Context, id []byte, blobIDs [][]byte) ([]*syncv1.BlobDownload, error) {
	s.blobUrlsID = append([]byte(nil), id...)
	s.blobUrlsIDs = blobIDs
	return s.blobDownloads, s.blobUrlsErr
}

type stubShareBlobReader struct {
	body        []byte
	err         error
	calledURL   string
	calledRange [2]int64
	calls       int
}

func (r *stubShareBlobReader) GetBlobPart(_ context.Context, location transfer.BlobLocation, from, size int64) ([]byte, error) {
	r.calls++
	r.calledURL, r.calledRange = location.URL, [2]int64{from, size}
	return r.body, r.err
}

func TestShares_AppendLogEntry(t *testing.T) {
	t.Parallel()
	client := &stubShareClient{appendResp: &syncv1.AppendShareLogEntryResponse{Committed: true}}
	shares := NewShares(client, &stubShareBlobReader{})

	entry := &share.LogEntry{
		ShareRootID:   bytes.Repeat([]byte{0x01}, 16),
		PrevHash:      bytes.Repeat([]byte{0x03}, 32),
		SubjectKey:    bytes.Repeat([]byte{0x04}, 32),
		AuthorKey:     bytes.Repeat([]byte{0x05}, 32),
		Version:       2,
		Epoch:         1,
		Kind:          share.LogRemoveReader,
		OwnerBody:     []byte("owner"),
		ShareBody:     []byte("share"),
		PrevKeySeal:   []byte("prev-key"),
		KeyCommitment: bytes.Repeat([]byte{0x08}, 32),
		Signature:     bytes.Repeat([]byte{0x07}, 64),
	}
	seals := []*share.MemberSeal{{ReaderKey: bytes.Repeat([]byte{0x06}, 32), Sealed: []byte("sealed-key")}}

	committed, err := shares.AppendLogEntry(t.Context(), entry, seals, 7)
	if err != nil || !committed {
		t.Fatalf("AppendLogEntry() = %v, %v, want true, nil", committed, err)
	}
	got := client.appendedEntry
	if got == nil || !bytes.Equal(got.GetShareRootId(), entry.ShareRootID) || !bytes.Equal(got.GetVaultId(), entry.VaultID) ||
		!bytes.Equal(got.GetPrevHash(), entry.PrevHash) || !bytes.Equal(got.GetSubjectRootSignKey(), entry.SubjectKey) ||
		!bytes.Equal(got.GetAuthorDeviceSignKey(), entry.AuthorKey) || got.GetVersion() != 2 || got.GetEpoch() != 1 ||
		got.GetKind() != syncv1.ShareLogKind_SHARE_LOG_KIND_REMOVE_READER || !bytes.Equal(got.GetEncOwnerBody(), entry.OwnerBody) ||
		!bytes.Equal(got.GetEncShareBody(), entry.ShareBody) || !bytes.Equal(got.GetPrevKeySeal(), entry.PrevKeySeal) ||
		!bytes.Equal(got.GetKeyCommitment(), entry.KeyCommitment) || !bytes.Equal(got.GetSignature(), entry.Signature) {
		t.Fatalf("converted wire entry mismatch: %+v", got)
	}
	if len(client.appendedSeals) != 1 || !bytes.Equal(client.appendedSeals[0].GetReaderRootSignKey(), seals[0].ReaderKey) ||
		!bytes.Equal(client.appendedSeals[0].GetSealed(), seals[0].Sealed) {
		t.Errorf("seals = %+v, want the one seal beside the entry", client.appendedSeals)
	}
	if client.appendedRevokes != 7 {
		t.Errorf("reader revokes = %d, want 7", client.appendedRevokes)
	}

	client.appendResp = nil
	client.appendErr = syncprotocol.ErrReaderRefused
	committed, err = shares.AppendLogEntry(t.Context(), entry, seals, 0)
	if committed || !errors.Is(err, share.ErrReaderNotAdded) {
		t.Errorf("AppendLogEntry(ErrReaderRefused) = %v, %v, want false, ErrReaderNotAdded", committed, err)
	}

	client.appendedEntry = nil
	entry.Kind, entry.PrevKeySeal, entry.KeyCommitment = share.LogAddReader, nil, nil
	committed, err = shares.AppendLogEntry(t.Context(), entry, append(seals, seals[0]), 0)
	if committed || !errors.Is(err, syncprotocol.ErrInvalidShareLogEntry) || client.appendedEntry != nil {
		t.Errorf("AppendLogEntry(an add with two seals) = %v, %v, want false, ErrInvalidShareLogEntry and no call", committed, err)
	}
}

func TestShares_ListOwnedShares(t *testing.T) {
	t.Parallel()
	rootA := bytes.Repeat([]byte{0x11}, 16)
	vaultA := bytes.Repeat([]byte{0x12}, 16)
	rootB := bytes.Repeat([]byte{0x13}, 16)
	vaultB := bytes.Repeat([]byte{0x14}, 16)

	client := &stubShareClient{
		summaries: []*syncv1.ShareSummary{
			{ShareRootId: rootA, VaultId: vaultA, HeadVersion: 4, Epoch: 2, IsClosed: false},
			{ShareRootId: rootB, VaultId: vaultB, HeadVersion: 9, Epoch: 5, IsClosed: true},
		},
	}
	shares := NewShares(client, &stubShareBlobReader{})

	got, err := shares.ListOwnedShares(t.Context())
	if err != nil {
		t.Fatalf("ListOwnedShares() error = %v", err)
	}
	if len(got) != 2 || !bytes.Equal(got[0].ShareRootID, rootA) || !bytes.Equal(got[0].VaultID, vaultA) ||
		got[0].HeadVersion != 4 || got[0].Epoch != 2 || got[0].IsClosed ||
		!bytes.Equal(got[1].ShareRootID, rootB) || !bytes.Equal(got[1].VaultID, vaultB) ||
		got[1].HeadVersion != 9 || got[1].Epoch != 5 || !got[1].IsClosed {
		t.Errorf("ListOwnedShares() = %+v", got)
	}

	client.listErr = syncprotocol.ErrNoShare
	if _, err := shares.ListOwnedShares(t.Context()); !errors.Is(err, share.ErrNoShare) {
		t.Errorf("ListOwnedShares(error) = %v, want ErrNoShare", err)
	}
}

func TestShares_GetLog(t *testing.T) {
	t.Parallel()
	shareID := bytes.Repeat([]byte{0x21}, 16)
	vaultID := bytes.Repeat([]byte{0x22}, 16)
	chainBytes := []byte("owner-chain")
	wireEntry := &syncv1.ShareLogEntry{
		ShareRootId:         shareID,
		VaultId:             vaultID,
		PrevHash:            bytes.Repeat([]byte{0x24}, 32),
		SubjectRootSignKey:  bytes.Repeat([]byte{0x25}, 32),
		AuthorDeviceSignKey: bytes.Repeat([]byte{0x26}, 32),
		Version:             3,
		Epoch:               2,
		Kind:                syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE,
		EncOwnerBody:        []byte("enc-owner"),
		EncShareBody:        []byte("enc-share"),
		PrevKeySeal:         []byte("prev-seal"),
		KeyCommitment:       bytes.Repeat([]byte{0x28}, 32),
		Signature:           bytes.Repeat([]byte{0x27}, 64),
	}

	client := &stubShareClient{logResp: &syncv1.GetShareLogResponse{
		Entries: []*syncv1.ShareLogEntry{nil, wireEntry}, OwnerChain: chainBytes,
		ReaderSeal: &syncv1.ReaderSeal{Epoch: 2, Sealed: []byte("reader-seal")},
	}}
	shares := NewShares(client, &stubShareBlobReader{})

	page, err := shares.GetLog(t.Context(), shareID, 5)
	if err != nil {
		t.Fatalf("GetLog() error = %v", err)
	}
	if !bytes.Equal(client.logID, shareID) || client.logSinceVersion != 5 {
		t.Errorf("GetShareLog args = (%x, %d), want (%x, 5)", client.logID, client.logSinceVersion, shareID)
	}
	if !bytes.Equal(page.OwnerChain, chainBytes) || len(page.Entries) != 2 || page.Entries[0] != nil {
		t.Fatalf("GetLog() = %+v, want [nil, entry] and the chain %q", page, chainBytes)
	}
	entry := page.Entries[1]
	if !bytes.Equal(entry.ShareRootID, shareID) || !bytes.Equal(entry.VaultID, vaultID) ||
		!bytes.Equal(entry.PrevHash, wireEntry.GetPrevHash()) || !bytes.Equal(entry.SubjectKey, wireEntry.GetSubjectRootSignKey()) ||
		!bytes.Equal(entry.AuthorKey, wireEntry.GetAuthorDeviceSignKey()) || entry.Version != 3 || entry.Epoch != 2 ||
		entry.Kind != share.LogRotate || !bytes.Equal(entry.OwnerBody, wireEntry.GetEncOwnerBody()) ||
		!bytes.Equal(entry.ShareBody, wireEntry.GetEncShareBody()) || !bytes.Equal(entry.PrevKeySeal, wireEntry.GetPrevKeySeal()) ||
		!bytes.Equal(entry.KeyCommitment, wireEntry.GetKeyCommitment()) || !bytes.Equal(entry.Signature, wireEntry.GetSignature()) {
		t.Errorf("converted log entry mismatch: %+v", entry)
	}
	if page.Seal == nil || page.Seal.Epoch != 2 || !bytes.Equal(page.Seal.Sealed, []byte("reader-seal")) {
		t.Errorf("seal = %+v, want the seal of epoch 2", page.Seal)
	}

	client.logResp = &syncv1.GetShareLogResponse{Entries: []*syncv1.ShareLogEntry{wireEntry}}
	if page, err := shares.GetLog(t.Context(), shareID, 5); err != nil || page.Seal != nil {
		t.Errorf("GetLog() without a reader seal = %+v, %v, want no seal", page.Seal, err)
	}

	client.logErr = syncprotocol.ShareEndedError{Version: 11}
	_, err = shares.GetLog(t.Context(), shareID, 5)
	if ended, ok := errors.AsType[share.EndedError](err); !ok || ended.Version != 11 {
		t.Errorf("GetLog(ShareEndedError) = %v, want share.EndedError{Version: 11}", err)
	}
}

func TestShares_GetSharePage(t *testing.T) {
	t.Parallel()
	shareID := bytes.Repeat([]byte{0x31}, 16)
	revID := bytes.Repeat([]byte{0x32}, 32)
	metaHash := bytes.Repeat([]byte{0x33}, 32)

	client := &stubShareClient{
		changesResp: &syncv1.GetShareChangesResponse{
			Changes: []*syncv1.ShareChange{
				nil,
				{
					Change: &syncv1.StoredRevision{
						Revision: &syncv1.Revision{
							VaultId:     bytes.Repeat([]byte{0x34}, 16),
							FileId:      bytes.Repeat([]byte{0x35}, 16),
							Epoch:       2,
							FileVersion: 7,
						},
						RevId: revID,
						Seq:   15,
					},
					EncMetaHash: metaHash,
					Left:        true,
				},
			},
			NextSeq: 15,
			HasMore: true,
			Reset_:  true,
		},
	}
	shares := NewShares(client, &stubShareBlobReader{})

	page, err := shares.GetSharePage(t.Context(), shareID, 9, 50)
	if err != nil {
		t.Fatalf("GetSharePage() error = %v", err)
	}
	if !bytes.Equal(client.changesID, shareID) || client.changesSince != 9 || client.changesLimit != 50 {
		t.Errorf("GetShareChanges args = (%x, %d, %d)", client.changesID, client.changesSince, client.changesLimit)
	}
	if page.NextSeq != 15 || !page.HasMore || !page.IsReset || len(page.Changes) != 2 || page.Changes[0] != nil {
		t.Fatalf("page = %+v", page)
	}
	change := page.Changes[1]
	if !change.HasLeft || !bytes.Equal(change.MetaHash, metaHash) || change.Stored == nil ||
		!bytes.Equal(change.Stored.ID, revID) || change.Stored.Seq != 15 ||
		change.Stored.Revision == nil || change.Stored.Revision.Epoch != 2 || change.Stored.Revision.FileVersion != 7 {
		t.Errorf("change[1] = %+v", change)
	}

	client.changesErr = accountprotocol.RateLimitedError{RetryAfter: 12 * time.Second}
	_, err = shares.GetSharePage(t.Context(), shareID, 9, 50)
	if limited, ok := errors.AsType[share.RateLimitedError](err); !ok || limited.RetryAfter != 12*time.Second {
		t.Errorf("GetSharePage(RateLimitedError) = %v, want RateLimitedError{12s}", err)
	}
}

func TestShares_GetShareBlob(t *testing.T) {
	t.Parallel()
	shareID := bytes.Repeat([]byte{0x41}, 16)
	blobID := bytes.Repeat([]byte{0x42}, 16)

	t.Run("success fetches blob from url", func(t *testing.T) {
		client := &stubShareClient{
			blobDownloads: []*syncv1.BlobDownload{{BlobId: blobID, Found: true, Url: "https://storage.example/blob-1"}},
		}
		blobs := &stubShareBlobReader{body: []byte("blob-content")}
		got, err := NewShares(client, blobs).GetShareBlob(t.Context(), shareID, blobID, 12)
		if err != nil || !bytes.Equal(got, []byte("blob-content")) {
			t.Fatalf("GetShareBlob() = %q, %v, want blob-content, nil", got, err)
		}
		if !bytes.Equal(client.blobUrlsID, shareID) || len(client.blobUrlsIDs) != 1 || !bytes.Equal(client.blobUrlsIDs[0], blobID) {
			t.Errorf("GetShareBlobUrls args = (%x, %x)", client.blobUrlsID, client.blobUrlsIDs)
		}
		if blobs.calls != 1 || blobs.calledURL != "https://storage.example/blob-1" || blobs.calledRange != [2]int64{0, 12} {
			t.Errorf("GetBlobPart calls=%d url=%q range=%v, want one read of 12 bytes from 0", blobs.calls, blobs.calledURL, blobs.calledRange)
		}
	})

	t.Run("blob urls error classified", func(t *testing.T) {
		client := &stubShareClient{blobUrlsErr: syncprotocol.ErrNoShare}
		blobs := &stubShareBlobReader{}
		if _, err := NewShares(client, blobs).GetShareBlob(t.Context(), shareID, blobID, 12); !errors.Is(err, share.ErrNoShare) {
			t.Errorf("error = %v, want ErrNoShare", err)
		}
		if blobs.calls != 0 {
			t.Errorf("GetBlobPart calls = %d, want 0", blobs.calls)
		}
	})

	t.Run("missing or wrong count returns ErrBlobMissing", func(t *testing.T) {
		for name, downloads := range map[string][]*syncv1.BlobDownload{
			"empty":     nil,
			"not found": {{BlobId: blobID, Found: false}},
			"two items": {
				{BlobId: blobID, Found: true, Url: "https://storage.example/1"},
				{BlobId: blobID, Found: true, Url: "https://storage.example/2"},
			},
		} {
			client := &stubShareClient{blobDownloads: downloads}
			blobs := &stubShareBlobReader{}
			if _, err := NewShares(client, blobs).GetShareBlob(t.Context(), shareID, blobID, 12); !errors.Is(err, transfer.ErrBlobMissing) {
				t.Errorf("%s: error = %v, want ErrBlobMissing", name, err)
			}
			if blobs.calls != 0 {
				t.Errorf("%s: GetBlobPart calls = %d, want 0", name, blobs.calls)
			}
		}
	})

	t.Run("blob reader error propagates", func(t *testing.T) {
		readErr := errors.New("download failed")
		client := &stubShareClient{
			blobDownloads: []*syncv1.BlobDownload{{BlobId: blobID, Found: true, Url: "https://storage.example/blob-2"}},
		}
		blobs := &stubShareBlobReader{err: readErr}
		if _, err := NewShares(client, blobs).GetShareBlob(t.Context(), shareID, blobID, 12); !errors.Is(err, readErr) {
			t.Errorf("error = %v, want %v", err, readErr)
		}
	})
}

func TestClassifyShareError(t *testing.T) {
	t.Parallel()
	if got := classifyShareError(nil); got != nil {
		t.Errorf("classifyShareError(nil) = %v, want nil", got)
	}

	wrappedEnded := fmt.Errorf("rpc: %w", syncprotocol.ShareEndedError{Version: 7})
	gotEnded := classifyShareError(wrappedEnded)
	if ended, ok := errors.AsType[share.EndedError](gotEnded); !ok || ended.Version != 7 || !errors.Is(gotEnded, wrappedEnded) {
		t.Errorf("classifyShareError(ShareEndedError) = %v", gotEnded)
	}

	wrappedRate := fmt.Errorf("rpc: %w", accountprotocol.RateLimitedError{RetryAfter: 30 * time.Second})
	gotRate := classifyShareError(wrappedRate)
	if limited, ok := errors.AsType[share.RateLimitedError](gotRate); !ok || limited.RetryAfter != 30*time.Second || !errors.Is(gotRate, wrappedRate) {
		t.Errorf("classifyShareError(RateLimitedError) = %v", gotRate)
	}

	gotNoShare := classifyShareError(syncprotocol.ErrNoShare)
	if !errors.Is(gotNoShare, share.ErrNoShare) || !errors.Is(gotNoShare, syncprotocol.ErrNoShare) {
		t.Errorf("classifyShareError(ErrNoShare) = %v", gotNoShare)
	}

	gotReader := classifyShareError(syncprotocol.ErrReaderRefused)
	if !errors.Is(gotReader, share.ErrReaderNotAdded) || !errors.Is(gotReader, syncprotocol.ErrReaderRefused) {
		t.Errorf("classifyShareError(ErrReaderRefused) = %v", gotReader)
	}

	other := errors.New("other error")
	if got := classifyShareError(other); !errors.Is(got, other) {
		t.Errorf("classifyShareError(other) = %v, want %v", got, other)
	}
}

func TestShareFormat_AndRevisionFormatShareMethods(t *testing.T) {
	t.Parallel()
	var format ShareFormat
	if err := format.CheckEntry(nil); !errors.Is(err, syncprotocol.ErrInvalidShareLogEntry) {
		t.Errorf("CheckEntry(nil) = %v, want ErrInvalidShareLogEntry", err)
	}

	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	createEntry := &share.LogEntry{
		ShareRootID:   bytes.Repeat([]byte{0x51}, 16),
		VaultID:       bytes.Repeat([]byte{0x52}, 16),
		AuthorKey:     device.Public().Sign,
		Version:       1,
		Epoch:         0,
		Kind:          share.LogCreate,
		OwnerBody:     []byte("owner-body"),
		ShareBody:     []byte("share-body"),
		Signature:     bytes.Repeat([]byte{0x53}, 64),
		KeyCommitment: bytes.Repeat([]byte{0x54}, 32),
	}
	if err := format.CheckEntry(createEntry); err != nil {
		t.Fatalf("CheckEntry(valid) error = %v", err)
	}
	msg := format.GetEntryMessage(createEntry)
	if len(msg) == 0 || !bytes.Equal(msg, syncprotocol.GetShareLogEntryMessage(convertWireLogEntry(createEntry))) {
		t.Errorf("GetEntryMessage mismatch")
	}
	sig := device.SignForPlugin(accountprotocol.SignInPluginID, msg)
	createEntry.Signature = sig[:]
	if !format.VerifySignature(device.Public().Sign, createEntry.Signature, msg) {
		t.Error("VerifySignature(valid) = false, want true")
	}
	if format.VerifySignature(device.Public().Sign, createEntry.Signature, []byte("tampered")) {
		t.Error("VerifySignature(tampered) = true, want false")
	}
	if format.VerifySignature(device.Public().Sign, []byte("short"), msg) {
		t.Error("VerifySignature(short) = true, want false")
	}
	entryID := format.GetEntryID(createEntry)
	if entryID != syncprotocol.GetShareLogEntryID(convertWireLogEntry(createEntry)) || entryID == ([32]byte{}) {
		t.Errorf("GetEntryID = %x", entryID)
	}

	var revFormat RevisionFormat
	if err := revFormat.CheckShareRevision(nil); !errors.Is(err, syncprotocol.ErrInvalidRevision) {
		t.Errorf("CheckShareRevision(nil) = %v, want ErrInvalidRevision", err)
	}
	if err := revFormat.CheckShareRevision(&note.SharedRevision{MetaHash: bytes.Repeat([]byte{0x61}, 32)}); !errors.Is(err, syncprotocol.ErrInvalidRevision) {
		t.Errorf("CheckShareRevision(nil Stored) = %v, want ErrInvalidRevision", err)
	}

	rev := &note.Revision{
		VaultID:       bytes.Repeat([]byte{0x62}, 16),
		FileID:        bytes.Repeat([]byte{0x63}, 16),
		BlobID:        bytes.Repeat([]byte{0x64}, 16),
		BlobHash:      bytes.Repeat([]byte{0x65}, 32),
		BlobSize:      128,
		EncryptedMeta: []byte("meta"),
		PathHash:      bytes.Repeat([]byte{0x66}, 32),
		ShareRootID:   bytes.Repeat([]byte{0x67}, 16),
		AuthorKey:     device.Public().Sign,
		Signature:     bytes.Repeat([]byte{0x68}, 64),
		FileVersion:   1,
	}
	metaHash := [32]byte{1, 2, 3, 4}
	sharedRev := &note.SharedRevision{
		Stored:   &note.StoredRevision{Revision: rev, ID: bytes.Repeat([]byte{0x69}, 32), Seq: 1},
		MetaHash: metaHash[:],
		HasLeft:  false,
	}
	if err := revFormat.CheckShareRevision(sharedRev); err != nil {
		t.Fatalf("CheckShareRevision(valid) error = %v", err)
	}

	leftRev := *rev
	leftRev.EncryptedMeta = nil
	sharedLeft := &note.SharedRevision{
		Stored:   &note.StoredRevision{Revision: &leftRev, ID: bytes.Repeat([]byte{0x69}, 32), Seq: 2},
		MetaHash: metaHash[:],
		HasLeft:  true,
	}
	if err := revFormat.CheckShareRevision(sharedLeft); err != nil {
		t.Fatalf("CheckShareRevision(left without meta) error = %v", err)
	}

	otherHash := [32]byte{9, 8, 7, 6}
	gotRevID := revFormat.GetShareRevisionID(rev, metaHash)
	if gotRevID != syncprotocol.GetRevisionIDWithMetaHash(convertWireRevision(rev), metaHash) || gotRevID == revFormat.GetShareRevisionID(rev, otherHash) {
		t.Errorf("GetShareRevisionID mismatch: %x", gotRevID)
	}
	gotRevMsg := revFormat.GetShareRevisionMessage(rev, metaHash)
	if !bytes.Equal(gotRevMsg, syncprotocol.GetRevisionMessageWithMetaHash(convertWireRevision(rev), metaHash)) ||
		bytes.Equal(gotRevMsg, revFormat.GetShareRevisionMessage(rev, otherHash)) {
		t.Errorf("GetShareRevisionMessage mismatch")
	}
}

func (s *stubShareClient) GetShareReaderChains(context.Context, []byte, [][]byte) (*syncv1.GetShareReaderChainsResponse, error) {
	return &syncv1.GetShareReaderChainsResponse{Chains: s.readerChains, ReaderRevokes: 3}, s.readerChainsErr
}

func TestReaderChains_GetReaderChains_ReturnsTheChainsByTheHexOfTheRootAndMapsNoShare(t *testing.T) {
	root := bytes.Repeat([]byte{0xab}, 32)
	client := &stubShareClient{readerChains: []*syncv1.ShareReaderChain{{ReaderRootSignKey: root, Chain: []byte("chain")}}}

	chains, err := NewReaderChains(client).GetReaderChains(t.Context(), bytes.Repeat([]byte{1}, 16), [][]byte{root})

	if err != nil || len(chains.Chains) != 1 || string(chains.Chains[fmt.Sprintf("%x", root)]) != "chain" || chains.ReaderRevokes != 3 {
		t.Errorf("chains = %+v, error = %v, want the chain of the root and 3 reader revokes", chains, err)
	}
	client.readerChainsErr = syncprotocol.ErrNoShare
	if _, err := NewReaderChains(client).GetReaderChains(t.Context(), bytes.Repeat([]byte{1}, 16), [][]byte{root}); !errors.Is(err, share.ErrNoShare) {
		t.Errorf("error = %v, want ErrNoShare", err)
	}
}

func TestShares_ListOwnedShares_MarksARotationOnlyWhenTheServerSetIt(t *testing.T) {
	t.Parallel()
	above := uint32(0)
	client := &stubShareClient{
		summaries: []*syncv1.ShareSummary{
			{ShareRootId: []byte("marked"), RotateAboveEpoch: &above},
			{ShareRootId: []byte("unmarked")},
		},
	}

	got, err := NewShares(client, &stubShareBlobReader{}).ListOwnedShares(t.Context())

	if err != nil || len(got) != 2 {
		t.Fatalf("ListOwnedShares() = %+v, %v, want two shares", got, err)
	}
	if !got[0].Rotation.IsSet || got[1].Rotation.IsSet {
		t.Errorf("rotation marks = %v and %v, want the first set at epoch 0 and the second unset", got[0].Rotation, got[1].Rotation)
	}
}
