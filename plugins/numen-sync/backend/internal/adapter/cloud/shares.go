package cloud

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// Shares carries the logs and revisions of shared folders.
type Shares struct {
	client shareClient
	blobs  shareBlobReader
}

type shareClient interface {
	AppendShareLog(ctx context.Context, request *syncv1.AppendShareLogEntryRequest) (*syncv1.AppendShareLogEntryResponse, error)
	ListShares(ctx context.Context) ([]*syncv1.ShareSummary, error)
	GetShareLog(ctx context.Context, id []byte, sinceVersion uint64) (*syncv1.GetShareLogResponse, error)
	GetShareChanges(ctx context.Context, id []byte, sinceSeq uint64, limit uint32) (*syncv1.GetShareChangesResponse, error)
	GetShareBlobUrls(ctx context.Context, id []byte, blobIDs [][]byte) ([]*syncv1.BlobDownload, error)
}

type shareBlobReader interface {
	GetBlobPart(ctx context.Context, location transfer.BlobLocation, from, size int64) ([]byte, error)
}

// NewShares returns the typed share client over the cloud operations.
func NewShares(client shareClient, blobs shareBlobReader) *Shares {
	return &Shares{client: client, blobs: blobs}
}

// AppendLogEntry appends the entry with the seals of the key of its epoch beside it, and the count of reader revokes the seals were
// made after. An entry or seals the protocol does not allow are refused before the call.
func (s *Shares) AppendLogEntry(ctx context.Context, entry *share.LogEntry, seals []*share.MemberSeal, readerRevokes uint64) (bool, error) {
	wire := make([]*syncv1.ShareSeal, 0, len(seals))
	for _, seal := range seals {
		wire = append(wire, &syncv1.ShareSeal{ReaderRootSignKey: seal.ReaderKey, Sealed: seal.Sealed})
	}
	request := &syncv1.AppendShareLogEntryRequest{Entry: convertWireLogEntry(entry), Seals: wire, ReaderRevokes: readerRevokes}
	if err := syncprotocol.CheckShareLogAppend(request); err != nil {
		return false, err
	}
	result, err := s.client.AppendShareLog(ctx, request)
	return result.GetCommitted(), classifyShareError(err)
}

func (s *Shares) ListOwnedShares(ctx context.Context) ([]share.Summary, error) {
	items, err := s.client.ListShares(ctx)
	if err != nil {
		return nil, classifyShareError(err)
	}
	summaries := make([]share.Summary, len(items))
	for i, item := range items {
		summaries[i] = share.Summary{
			ShareRootID: item.GetShareRootId(), VaultID: item.GetVaultId(), HeadVersion: item.GetHeadVersion(), Epoch: item.GetEpoch(), IsClosed: item.GetIsClosed(),
			Rotation: share.RotationMark{Epoch: item.GetRotateAboveEpoch(), IsSet: item.RotateAboveEpoch != nil},
		}
	}
	return summaries, nil
}

// GetLog reads every entry after the version, the chain of the owner and the seal the server keeps for the caller.
func (s *Shares) GetLog(ctx context.Context, id []byte, sinceVersion uint64) (share.LogPage, error) {
	read, err := s.client.GetShareLog(ctx, id, sinceVersion)
	if err != nil {
		return share.LogPage{}, classifyShareError(err)
	}
	listed := make([]*share.LogEntry, len(read.GetEntries()))
	for i, entry := range read.GetEntries() {
		listed[i] = convertLogEntry(entry)
	}
	var seal *share.ReaderSeal
	if served := read.GetReaderSeal(); served != nil {
		seal = &share.ReaderSeal{Epoch: served.GetEpoch(), Sealed: served.GetSealed()}
	}
	return share.LogPage{Entries: listed, OwnerChain: read.GetOwnerChain(), Seal: seal}, nil
}

func (s *Shares) GetSharePage(ctx context.Context, id []byte, sinceSeq uint64, limit uint32) (note.SharePage, error) {
	page, err := s.client.GetShareChanges(ctx, id, sinceSeq, limit)
	if err != nil {
		return note.SharePage{}, classifyShareError(err)
	}
	changes := make([]*note.SharedRevision, len(page.GetChanges()))
	for i, change := range page.GetChanges() {
		if change != nil {
			changes[i] = &note.SharedRevision{Stored: convertStoredRevision(change.GetChange()), MetaHash: change.GetEncMetaHash(), HasLeft: change.GetLeft()}
		}
	}
	return note.SharePage{Changes: changes, NextSeq: page.GetNextSeq(), HasMore: page.GetHasMore(), IsReset: page.GetReset_()}, nil
}

func (s *Shares) GetShareBlob(ctx context.Context, id, blobID []byte, size int64) ([]byte, error) {
	found, err := s.client.GetShareBlobUrls(ctx, id, [][]byte{blobID})
	if err != nil {
		return nil, classifyShareError(err)
	}
	if len(found) != 1 || !found[0].GetFound() {
		return nil, transfer.ErrBlobMissing
	}
	return s.blobs.GetBlobPart(ctx, convertDownload(found[0]), 0, size)
}

func classifyShareError(err error) error {
	if ended, isEnded := errors.AsType[syncprotocol.ShareEndedError](err); isEnded {
		return share.EndedError{Version: ended.Version, Cause: err}
	}
	if limited, isLimited := errors.AsType[accountprotocol.RateLimitedError](err); isLimited {
		return share.RateLimitedError{RetryAfter: limited.RetryAfter, Cause: err}
	}
	switch {
	case errors.Is(err, syncprotocol.ErrNoShare):
		return classifiedError{error: err, kind: share.ErrNoShare}
	case errors.Is(err, syncprotocol.ErrShareFull):
		return classifiedError{error: err, kind: share.ErrShareFull}
	case errors.Is(err, syncprotocol.ErrLogFull):
		return classifiedError{error: err, kind: share.ErrShareLogFull}
	case errors.Is(err, syncprotocol.ErrReaderRefused):
		return classifiedError{error: err, kind: share.ErrReaderNotAdded}
	default:
		return classifyError(err)
	}
}

func convertLogEntry(entry *syncv1.ShareLogEntry) *share.LogEntry {
	if entry == nil {
		return nil
	}
	return &share.LogEntry{
		ShareRootID: entry.GetShareRootId(), VaultID: entry.GetVaultId(), PrevHash: entry.GetPrevHash(), SubjectKey: entry.GetSubjectRootSignKey(),
		AuthorKey: entry.GetAuthorDeviceSignKey(), Version: entry.GetVersion(), Epoch: entry.GetEpoch(), Kind: share.LogKind(entry.GetKind()),
		OwnerBody: entry.GetEncOwnerBody(), ShareBody: entry.GetEncShareBody(), PrevKeySeal: entry.GetPrevKeySeal(), KeyCommitment: entry.GetKeyCommitment(), Signature: entry.GetSignature(),
	}
}

func convertWireLogEntry(entry *share.LogEntry) *syncv1.ShareLogEntry {
	if entry == nil {
		return nil
	}
	return &syncv1.ShareLogEntry{
		ShareRootId: entry.ShareRootID, VaultId: entry.VaultID, PrevHash: entry.PrevHash, SubjectRootSignKey: entry.SubjectKey,
		AuthorDeviceSignKey: entry.AuthorKey, Version: entry.Version, Epoch: entry.Epoch, Kind: syncv1.ShareLogKind(entry.Kind),
		EncOwnerBody: entry.OwnerBody, EncShareBody: entry.ShareBody, PrevKeySeal: entry.PrevKeySeal, KeyCommitment: entry.KeyCommitment, Signature: entry.Signature,
	}
}

// ShareFormat supplies the v2 signed representation of a share log entry.
type ShareFormat struct{}

func (ShareFormat) CheckEntry(entry *share.LogEntry) error {
	return syncprotocol.CheckShareLogEntry(convertWireLogEntry(entry))
}

func (ShareFormat) GetEntryID(entry *share.LogEntry) [32]byte {
	return syncprotocol.GetShareLogEntryID(convertWireLogEntry(entry))
}

func (ShareFormat) GetEntryMessage(entry *share.LogEntry) []byte {
	return syncprotocol.GetShareLogEntryMessage(convertWireLogEntry(entry))
}

func (ShareFormat) VerifySignature(key, signature, message []byte) bool {
	return verifySignature(key, signature, message)
}

func (RevisionFormat) CheckShareRevision(change *note.SharedRevision) error {
	var wire *syncv1.ShareChange
	if change != nil {
		wire = &syncv1.ShareChange{Left: change.HasLeft, EncMetaHash: change.MetaHash}
		if stored := change.Stored; stored != nil {
			wire.Change = &syncv1.StoredRevision{Revision: convertWireRevision(stored.Revision), RevId: stored.ID, Seq: stored.Seq}
		}
	}
	return syncprotocol.CheckShareRevision(wire)
}

func (RevisionFormat) GetShareRevisionID(rev *note.Revision, metaHash [32]byte) [32]byte {
	return syncprotocol.GetRevisionIDWithMetaHash(convertWireRevision(rev), metaHash)
}

func (RevisionFormat) GetShareRevisionMessage(rev *note.Revision, metaHash [32]byte) []byte {
	return syncprotocol.GetRevisionMessageWithMetaHash(convertWireRevision(rev), metaHash)
}
